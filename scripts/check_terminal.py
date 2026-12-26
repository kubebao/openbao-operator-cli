"""Exercise the built CLI on a pseudo-terminal and a pipe using only a loopback API."""

from datetime import datetime, timezone
import errno
import fcntl
import json
import os
from pathlib import Path
import pty
import shlex
import struct
import subprocess
import sys
import tempfile
import termios
import threading
from http.server import BaseHTTPRequestHandler, HTTPServer

CONTEXT = "Main 'east' testing"
GROUP = "openbao.org"
DISCOVERY = f"/apis/{GROUP}/v1alpha1"
CLUSTER = DISCOVERY + "/namespaces/security/openbaoclusters/prod"
CONFIG = "/apis/config.kubebao.org/v1alpha1/namespaces/platform/"
POLICY = CONFIG + "openbaopolicies/app-read"
CONNECTION = CONFIG + "openbaoconnections/handoff"


class Fixture(BaseHTTPRequestHandler):
    def log_message(self, *args):
        pass

    def send_error(self, code, *args):
        # Record unsupported methods even if the CLI ignores the response.
        self.server.reads.append(f"unexpected {self.command}")
        super().send_error(code, *args)

    def do_GET(self):
        self.server.reads.append(self.path)
        if self.path == DISCOVERY:
            data = {"apiVersion": "v1", "kind": "APIResourceList", "groupVersion": f"{GROUP}/v1alpha1",
                    "resources": [{"name": "openbaoclusters", "kind": "OpenBaoCluster", "namespaced": True}]}
        elif self.path == CLUSTER:
            data = {"apiVersion": f"{GROUP}/v1alpha1", "kind": "OpenBaoCluster",
                    "metadata": {"namespace": "security", "name": "prod", "generation": 18,
                                 "resourceVersion": "7", "uid": "original"},
                    "spec": {"version": "2.6.4", "replicas": 3},
                    "status": {"observedGeneration": 18, "conditions": [
                        {"type": "Available", "status": "False", "observedGeneration": 18,
                         "reason": "NotReady", "message": "PRIVATE_CANARY"}]}}
        elif self.path in self.server.config:
            data = self.server.config[self.path]
        else:
            self.send_error(404)
            return
        if data is None:
            self.send_response(403)
            data = {"kind": "Status", "apiVersion": "v1", "message": "PRIVATE_CANARY"}
        else:
            self.send_response(200)
        self.send_header("Content-Type", "application/json")
        self.end_headers()
        self.wfile.write(json.dumps(data).encode())


def read_terminal(master, output):
    try:
        while chunk := os.read(master, 8192):
            output.extend(chunk)
    except OSError as err:
        if err.errno != errno.EIO:  # Linux returns EIO after the last slave closes.
            raise


def run(argv, env, width, expected_exit=0):
    def invoke(destination):
        result = subprocess.run(argv, env=env, stdout=destination, stderr=subprocess.PIPE, timeout=10)
        if result.returncode != expected_exit or b"PRIVATE_CANARY" in result.stderr or b"write_pending" in result.stderr:
            raise ValueError(f"Unexpected exit or error output for {argv[1:3]}")
        return result.stdout

    if not width:
        return invoke(subprocess.PIPE).decode()
    master, slave = pty.openpty()
    output = bytearray()
    try:
        fcntl.ioctl(slave, termios.TIOCSWINSZ, struct.pack("HHHH", 24, width, 0, 0))
        reader = threading.Thread(target=read_terminal, args=(master, output), daemon=True)
        reader.start()
        try:
            invoke(slave)
        finally:
            os.close(slave)
            reader.join(5)
        if reader.is_alive():
            raise RuntimeError("Terminal did not close")
    finally:
        os.close(master)
    return output.decode()


def check_width(text, width):
    for line in text.splitlines():
        if line.lstrip().startswith(("kubebao ", "kubectl ")):
            continue
        if width and len(line) > width:
            raise ValueError(f"Report exceeds {width} columns: {line!r}")


def observe(policy):
    status = policy["status"]
    binding = status["comparison"]
    status["enforcement"] = {
        "state": "Observed", "reason": "Compared", "policyUID": policy["metadata"]["uid"],
        "throughGeneration": policy["metadata"]["generation"], "reviewAction": binding["action"],
        "reviewStartedAt": datetime.now(timezone.utc).strftime("%Y-%m-%dT%H:%M:%SZ"),
        "version": 4, "inputDigest": "a" * 64, "connectionKind": "OpenBaoConnection",
        "connectionName": "handoff", "connectionNamespace": "platform", "connectionUID": binding["connectionUID"],
        "connectionGeneration": binding["connectionGeneration"], "clusterID": binding["clusterID"],
        "openBaoNamespace": "", "path": binding["path"]}
    status["lastSyncTime"] = datetime.now(timezone.utc).isoformat()


def check_config(exe, prefix, cfg, env, server):
    args = [*exe, "config", "status", "policy/app-read", "-n", "platform",
            "--connection", "handoff", "--kubeconfig", cfg]
    expected = [*prefix, "config", "check", "policy/app-read", "-n", "platform",
                "--connection", "handoff", "--require", "match", "--context", CONTEXT, "--kubeconfig", str(cfg)]
    for width in (80, 120, None):
        server.reads = []
        text = run(args, env, width)
        if server.reads != [POLICY, CONNECTION, POLICY] or "\x1b" in text or "PRIVATE_CANARY" in text:
            raise ValueError(f"Unexpected config reads or terminal formatting for {prefix} at width {width}")
        check_width(text, width)
        first = text.splitlines()[:24]
        if CONTEXT not in text.split("\n\n", 1)[0] or not any("matches" in line for line in first[:6]):
            raise ValueError("Selected context or policy result is missing")
        suggestion = next(line for line in first if " config check policy/app-read " in line)
        if shlex.split(suggestion) != expected:
            raise ValueError("The suggested check lost its invocation, connection, or selection")
    server.reads = []
    raw = run([*exe, *expected[len(prefix):], "--wait", "--color", "always", "-o", "json"], env, None)
    if server.reads != [POLICY, CONNECTION, POLICY] or len(raw.splitlines()) != 1:
        raise ValueError("Expected one read-only policy check")
    report = json.loads(raw)
    if (str(cfg) in raw or "PRIVATE_CANARY" in raw or "\x1b" in raw or report["target"]["context"] != CONTEXT or
            report["command"] != "config check" or report["resultCode"] != "satisfied" or
            report["policy"]["lastSyncAgeSeconds"] < 0):
        raise ValueError("Machine output contains private fields or loses the policy result")


def check_failures(exe, prefix, cfg, env, server, drift):
    original = server.config[POLICY]
    observe(drift)
    server.config[POLICY] = drift
    expected = [*prefix, "config", "check", "policy/app-read", "-n", "platform",
                "--connection", "handoff", "--require", "match", "--context", CONTEXT, "--kubeconfig", str(cfg)]
    for width in (80, 120):
        server.reads = []
        text = run([*exe, "config", "status", "policy/app-read", "-n", "platform", "--kubeconfig", cfg], env, width)
        suggestion = next(line for line in text.splitlines() if " config check policy/app-read " in line)
        if (server.reads != [POLICY] or shlex.split(suggestion) != expected or
                "another writer" not in " ".join(text.split()) or "Connection not checked" not in text):
            raise ValueError(f"Unbound drift lost its scope or writer guidance at width {width}")
    for sample, code, message in ((drift, 2, "Observe does not correct drift"), (None, 3, "Kubernetes denied")):
        server.config[POLICY] = sample
        for verb in ("status", "doctor", "check"):
            args = [*exe, "config", verb, "policy/app-read", "-n", "platform",
                    "--connection", "handoff", "--kubeconfig", cfg]
            if verb == "check":
                args.extend(["--require", "match"])
            for width in (48, None):
                server.reads = []
                text = run(args, env, width, 0 if sample and verb == "status" else code)
                check_width(text, width)
                if (server.reads != ([POLICY, CONNECTION, POLICY] if sample else [POLICY]) or
                        " config check policy/" in text or message not in " ".join(text.split()) or
                        "✓" in text or "PRIVATE_CANARY" in text or "\x1b" in text):
                    raise ValueError(f"Incorrect {verb} diagnosis at width {width}")
    server.config[POLICY] = original


def check_denials(exe, cfg, env, server):
    original = server.config[POLICY]
    for stage, reason in (("Compare", "InitialComparisonFailed"), ("Verify", "VerificationFailed")):
        policy = json.loads(json.dumps(original))
        status = policy["status"]
        status.pop("comparison", None)
        ready = status["conditions"][0]
        ready.update(status="False", reason=reason)
        status["conditions"] = [ready, dict(ready, type="Stalled", status="True")]
        status["problem"] = {"source": "OpenBao", "stage": stage, "code": "Forbidden"}
        if stage == "Verify":
            status["lastWrite"] = {
                "acknowledgedAt": status["lastSyncTime"], "generation": policy["metadata"]["generation"],
                "action": "Update", "connectionUID": "previous", "connectionGeneration": 2,
                "clusterID": "original", "openBaoNamespace": "team", "path": "sys/policies/acl/app-read"}
        server.config[POLICY] = policy
        for width in (48, 80, 120):
            server.reads = []
            text = run([*exe, "config", "check", "policy/app-read", "-n", "platform", "--connection", "handoff",
                        "--require", "match", "--kubeconfig", cfg], env, width, 3)
            check_width(text, width)
            if (server.reads != [POLICY, CONNECTION, POLICY] or text.count("Forbidden") != 1 or
                    f"OpenBao/{stage}/Forbidden" not in text or "KBAO-CONFIG-002" not in text or
                    text.count("Stalled=True") != 1 or "OpenBao administrator" not in " ".join(text.split()) or
                    (stage == "Verify") != ("UID previous" in text and "cluster original" in text)):
                raise ValueError(f"Incorrect {stage} diagnosis at width {width}")
    server.config[POLICY] = original


def check_held(exe, cfg, env, server, policy):
    original = server.config[POLICY]
    server.config[POLICY] = policy
    policy["spec"].update(initialSyncPolicy="RequireMatch", hcl="PRIVATE_CANARY")
    status = policy["status"]
    binding = status["comparison"]
    now = datetime.now(timezone.utc).strftime("%Y-%m-%dT%H:%M:%SZ")
    status.update(lastSyncTime=now, readStartedAt=now)
    status["enforcement"] = {
        "state": "Held", "reason": "TargetMissing", "policyUID": policy["metadata"]["uid"],
        "initialSyncPolicy": "RequireMatch", "throughGeneration": 2, "activationGeneration": 2,
        "establishedAt": now, "version": 4, "inputDigest": "a" * 64, "connectionKind": "OpenBaoConnection",
        "connectionName": "handoff", "connectionNamespace": "platform", "connectionUID": binding["connectionUID"],
        "connectionGeneration": binding["connectionGeneration"], "clusterID": binding["clusterID"],
        "openBaoNamespace": "", "path": binding["path"]}
    ready = status["conditions"][0]
    ready.update(status="False", reason="EnforcementHeld", message="PRIVATE_CANARY")
    status["conditions"] = [ready, dict(ready, type="Stalled", status="True")]
    # The reported comparison now matches. Only a new review can release the earlier hold.
    args = [*exe, "config", "check", "policy/app-read", "-n", "platform", "--connection", "handoff",
            "--require", "established", "--wait", "--wait-timeout", "1s", "--kubeconfig", cfg]
    for width in (48, 80, 120):
        server.reads = []
        text = run(args, env, width, 3)
        check_width(text, width)
        if (server.reads != [POLICY, CONNECTION, POLICY] or "TargetMissing" not in text or
                "No recreation is pending" not in " ".join(text.split()) or "✓" in text or "PRIVATE_CANARY" in text):
            raise ValueError(f"Incorrect held policy diagnosis at width {width}")
    server.reads = []
    raw = run([*args, "-o", "json"], env, None, 3)
    report = json.loads(raw)
    if (server.reads != [POLICY, CONNECTION, POLICY] or report["resultCode"] != "blocked" or report["established"]
            or report["waitResult"] != "stopped" or report["comparison"]["action"] != "None"
            or "inputDigest" in raw or "a" * 64 in raw or "PRIVATE_CANARY" in raw):
        raise ValueError("Held policy check returned misleading or private evidence")
    server.config[POLICY] = original


def check_partial_list(exe, cfg, env, server, policy):
    first = CONFIG + "openbaopolicies?limit=100"
    second = CONFIG + "openbaopolicies?continue=PRIVATE_CANARY&limit=100"
    server.config[first] = {
        "apiVersion": "config.kubebao.org/v1alpha1", "kind": "OpenBaoPolicyList",
        "metadata": {"resourceVersion": "14", "continue": "PRIVATE_CANARY"}, "items": [policy]}
    server.config[second] = None
    server.reads = []
    raw = run([*exe, "config", "list", "policies", "-n", "platform", "--kubeconfig", cfg, "-o", "json"], env, None, 3)
    report = json.loads(raw)
    if (server.reads != [first, second] or "PRIVATE_CANARY" in raw or report["exitCode"] != 3 or
            report["resultCode"] != "incomplete" or report["reason"] != "policies_denied" or
            len(report["policies"]) != 1 or not report["findings"]):
        raise ValueError("A denied continuation lost the partial result or exposed its token")


def check(binary, directory, server, kubectl):
    data = Path(__file__).resolve().parents[1] / "internal/cli/testdata/config.json"
    fixture = json.loads(data.read_text(encoding="utf-8"))
    server.config = {POLICY: fixture["observe"], CONNECTION: fixture["connection"]}
    for resource in server.config.values():
        resource["status"]["lastSyncTime"] = datetime.now(timezone.utc).isoformat()
        resource["status"]["conditions"][0]["message"] = "PRIVATE_CANARY"
    observe(server.config[POLICY])
    server.config[POLICY]["spec"]["hcl"] = "PRIVATE_CANARY"
    server.config[CONNECTION]["spec"]["address"] = "https://PRIVATE_CANARY"
    plugin = directory / "kubectl-kubebao"
    plugin.symlink_to(binary)
    cfg = directory / "it's a local kubeconfig"
    cfg.write_text(json.dumps({
        "apiVersion": "v1", "kind": "Config", "current-context": CONTEXT,
        "clusters": [{"name": "test", "cluster": {"server": f"http://127.0.0.1:{server.server_port}"}}],
        "contexts": [{"name": CONTEXT, "context": {"cluster": "test", "namespace": "security", "user": "test"}}],
        "users": [{"name": "test", "user": {}}],
    }), encoding="utf-8")
    env = {"NO_COLOR": "1", "TERM": "xterm-256color", "KUBECONFIG": str(directory / "absent"),
           "BAO_TOKEN": "PRIVATE_CANARY", "GOMAXPROCS": "2"}
    # Restrict kubectl discovery to this plugin, including searches for longer subcommands.
    env["PATH"] = str(directory)
    forwarding = [kubectl, "kubebao"] if kubectl else [plugin]
    server.reads = []
    version = run([binary, "version", "-o", "json"], env, None)
    if json.loads(version) != json.loads(run([*forwarding, "version", "-o", "json"], env, None)) or server.reads:
        raise ValueError("The plugin and standalone version reports differ")
    for exe, prefix in (([binary], ["kubebao"]), (forwarding, ["kubectl", "kubebao"])):
        server.reads = []
        if run([*exe, "config", "check", "policy/app-read", "--require", "match", "--kubeconfig", cfg],
               env, None, 1) or server.reads:
            raise ValueError("An incomplete invocation emitted a report or contacted Kubernetes")
        args = [*exe, "cluster", "status", "prod", "--api-group", GROUP, "--kubeconfig", cfg]
        for width in (80, 120, None):
            server.reads = []
            text = run(args, env, width)
            if server.reads != [DISCOVERY, CLUSTER] or "\x1b" in text or "PRIVATE_CANARY" in text:
                raise ValueError(f"Unexpected reads or terminal formatting for {prefix} at width {width}")
            if CONTEXT not in text or "False" not in text:
                raise ValueError("Selected context or condition is missing")
            suggestion = next(line for line in text.splitlines() if " cluster doctor prod " in line)
            if shlex.split(suggestion) != [*prefix, "cluster", "doctor", "prod", "-n", "security",
                                          "--api-group", GROUP, "--context", CONTEXT, "--kubeconfig", str(cfg)]:
                raise ValueError("The suggested command lost the invocation or connection")
        raw = run([*args, "-o", "json", "--color", "always"], env, None)
        if str(cfg) in raw or "PRIVATE_CANARY" in raw or "\x1b" in raw or json.loads(raw)["target"]["context"] != CONTEXT:
            raise ValueError("Machine output contains private fields or loses the target")
        check_config(exe, prefix, cfg, env, server)
        check_failures(exe, prefix, cfg, env, server, fixture["different"])
        check_partial_list(exe, cfg, env, server, fixture["different"])
        check_denials(exe, cfg, env, server)
        check_held(exe, cfg, env, server, fixture["enforce"])


def check_terminal(binary, kubectl=None):
    with HTTPServer(("127.0.0.1", 0), Fixture) as api, tempfile.TemporaryDirectory() as work:
        thread = threading.Thread(target=api.serve_forever, daemon=True)
        thread.start()
        try:
            check(binary, Path(work), api, kubectl)
        finally:
            api.shutdown()
            thread.join()
    print("Verified cluster and config reports at 48, 80 and 120 columns, NO_COLOR, pipes, JSON, plugin invocation and quoted suggestions.")


if __name__ == "__main__":
    check_terminal(Path(sys.argv[1]).resolve(strict=True))
