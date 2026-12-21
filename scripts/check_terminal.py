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


def run(argv, env, width):
    if not width:
        return subprocess.check_output(argv, env=env, timeout=10).decode()
    master, slave = pty.openpty()
    output = bytearray()
    try:
        fcntl.ioctl(slave, termios.TIOCSWINSZ, struct.pack("HHHH", 24, width, 0, 0))
        reader = threading.Thread(target=read_terminal, args=(master, output), daemon=True)
        reader.start()
        try:
            subprocess.run(argv, env=env, stdout=slave, timeout=10, check=True)
        finally:
            os.close(slave)
            reader.join(5)
        if reader.is_alive():
            raise RuntimeError("Terminal did not close")
    finally:
        os.close(master)
    return output.decode()


def check_config(exe, prefix, cfg, env, server):
    args = [exe, "config", "status", "policy/app-read", "-n", "platform",
            "--connection", "handoff", "--kubeconfig", cfg]
    expected = [*prefix, "config", "check", "policy/app-read", "-n", "platform",
                "--connection", "handoff", "--require", "match", "--context", CONTEXT, "--kubeconfig", str(cfg)]
    for width in (80, 120, None):
        server.reads = []
        text = run(args, env, width)
        if server.reads != [POLICY, CONNECTION, POLICY] or "\x1b" in text or "PRIVATE_CANARY" in text:
            raise ValueError(f"Unexpected config reads or terminal formatting for {prefix} at width {width}")
        first = text.splitlines()[:24]
        if CONTEXT not in first[0] or not any("matches" in line for line in first[:4]):
            raise ValueError("Selected context or policy result is missing")
        suggestion = next(line for line in first if " config check policy/app-read " in line)
        if shlex.split(suggestion) != expected:
            raise ValueError("The suggested check lost its invocation, connection, or selection")
    server.reads = []
    raw = run([exe, *expected[len(prefix):], "--wait", "--color", "always", "-o", "json"], env, None)
    if server.reads != [POLICY, CONNECTION, POLICY] or len(raw.splitlines()) != 1:
        raise ValueError("Expected one read-only policy check")
    report = json.loads(raw)
    if (str(cfg) in raw or "PRIVATE_CANARY" in raw or "\x1b" in raw or report["target"]["context"] != CONTEXT or
            report["command"] != "config check" or report["resultCode"] != "satisfied"):
        raise ValueError("Machine output contains private fields or loses the policy result")


def check(binary, directory, server):
    data = Path(__file__).resolve().parents[1] / "internal/cli/testdata/config.json"
    fixture = json.loads(data.read_text(encoding="utf-8"))
    server.config = {POLICY: fixture["observe"], CONNECTION: fixture["connection"]}
    for resource in server.config.values():
        resource["status"]["lastSyncTime"] = datetime.now(timezone.utc).isoformat()
        resource["status"]["conditions"][0]["message"] = "PRIVATE_CANARY"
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
    for exe, prefix in ((binary, ["kubebao"]), (plugin, ["kubectl", "kubebao"])):
        args = [exe, "cluster", "status", "prod", "--api-group", GROUP, "--kubeconfig", cfg]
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


if __name__ == "__main__":
    with HTTPServer(("127.0.0.1", 0), Fixture) as api, tempfile.TemporaryDirectory() as work:
        thread = threading.Thread(target=api.serve_forever, daemon=True)
        thread.start()
        try:
            check(Path(sys.argv[1]).resolve(strict=True), Path(work), api)
        finally:
            api.shutdown()
            thread.join()
    print("Verified cluster and config reports at 80 and 120 columns, NO_COLOR, pipes, JSON, plugin invocation and quoted suggestions.")
