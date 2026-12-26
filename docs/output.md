# Output and exit codes

Use `-o json` or `--output json` for automation. A reporting command writes the report to standard output
and a short error or result message to standard error on failure. Invalid flags, local input errors, and
credential selection failures can exit before a report exists.

## JSON reports

Resource reports share these fields. Check `schemaVersion` and `command` before reading command-specific facts.

| Field | Meaning |
| --- | --- |
| `schemaVersion` | `v1` for the command report |
| `command` | Canonical path such as `cluster check` or `config list policies`, independent of the executable name |
| `target` | Selected Kubernetes context, cluster, namespace, API group, and resource identity when available |
| `startedAt`, `completedAt` | UTC collection interval. A check reports its final sample. Offline diagnosis uses the capture interval |
| `collection` | Read scopes and outcomes. An empty array indicates that no reads were recorded |
| `resultCode`, `reason` | Result of the requested operation and a code that explains it |
| `findings` | Findings with stable rule IDs, severity, description, and evidence references |
| `missingEvidence` | Codes for missing, inconsistent, or unresolved evidence |
| `exitCode` | Process result for the report |

A list has one typed array, `clusters`, `policies`, or `connections`. Read `allNamespaces` and `collection`
before interpreting its size. A status report includes `observation` for a cluster, or `policy` and
`connection` as applicable. Policy status with `--connection` adds `verification.resultCode` and
`verification.reason`. A reported `comparison` can be stale or unverified. Use `config check` for a gate.

Configuration reports include `lastSyncAgeSeconds` for each policy or connection with a usable
`lastSyncTime`. The value counts whole seconds at the sample's `completedAt`, including for stale syncs.
Missing or inconsistent timestamps have no age. Read `freshness` for the age limit decision.
The v1 reason `write_pending` describes a reported difference in `Observe`. No correction is scheduled by
that mode. A held check returns `blocked` with reason `enforcement_held` and exit 3.
Check `readyReason` and `collection` to distinguish an operator failure from a denied Kubernetes read.

Read `policy.initialSyncPolicy` for the declared choice. The optional `policy.enforcement` object shows
the reported state, reason, recorded choice, binding, generations and available timestamps.
If the declaration or decision is invalid or unsupported, check `policy.enforcementIssue`.
A hold can retain its state and reason even when the binding is unavailable. Use `-v`
to compare the recorded decision binding with the current target. If the hold changes across reads,
`firstHoldReason` preserves the earlier reason. A single policy read or list cannot verify the binding.
Paired policy status, doctor, check and adoption reports include `established`. Only a verified
Enforce match sets this to `true`.
Use `--require established` when an Observe match must not pass.

Checks include `requirement`, `selected`, and `attempts`. For example, the following commands show a subset
of an availability check. Preserve the CLI exit code before processing JSON.

```sh
(
  result=0
  kubebao cluster check prod -n security --require available -o json > check.json || result=$?
  if test -s check.json; then
    jq '{command, requirement, resultCode, reason, exitCode}' check.json
  fi
  exit "$result"
)
```

For a current `Available=False` condition, the selected fields are as follows.

```json
{
  "command": "cluster check",
  "requirement": "available",
  "resultCode": "unmet",
  "reason": "unavailable",
  "exitCode": 2
}
```

A [control report](controls.md#output-and-permissions) separates `plan`, `submission`, and `assessment`.
The final result can be `observed` while the original submission still has outcome `unknown`. Saved
requests, support bundle format v3, and local version output have separate contracts.

## Exit codes

| Exit | Meaning |
| --- | --- |
| 0 | Report collected, assertion satisfied, or requested control stage completed. Read the stage in `resultCode`. |
| 1 | Invalid input, configuration or output failure, missing initial target, ambiguous API selection, or rejected request. |
| 2 | A check is `unmet`, doctor reached its threshold, or an adoption comparison reports a difference. |
| 3 | Required evidence is incomplete, a pinned target changed, or a control remains unresolved. |

A complete status or list can describe unhealthy resources and return 0. A completed support bundle can
include findings. Doctor uses `--fail-on warning` by default. Choose `info`, `warning`, `error`, or `none`.
Missing required evidence takes precedence over that threshold and retains confirmed findings.

Only `matching` returns 0 for [adoption](adoption.md#interpret-the-report). A blocked, unverified, or
unknown adoption assessment returns 3. A policy check uses `satisfied`, `unmet`, `blocked`, or `incomplete`.

## Gate a deployment on established enforcement

Withhold the release until you verify **both delivery and enforcement**. Generation 4 can still match
while the change for generation 5 is waiting. Even a successful `--wait` checks the selected generation.
The CLI cannot identify a Git revision or compare your reviewed policy text.

1. Pin the reviewed repository, full commit ID, effective spec and intended target in the release job.
   Verify the kubeconfig, context, Kubernetes server identity and expected OpenBao cluster ID.
2. Verify the latest successful application through your trusted delivery system. Check the issuer, source,
   revision, time and target. Stop on an attempt, a superseded record or missing proof. An unchanged spec
   can keep the same generation across revisions.
3. Have the delivery owner compare the stored spec privately with the approved spec, including defaults
   and exact HCL text. Bind the read to the same policy UID and generation after delivery. Stop on any
   difference. A label, status field or decision digest cannot replace this comparison.
4. [Verify established enforcement](config.md#verify-established-enforcement) on that target. Require a
   fresh comparison that started after delivery. Discard the result if the target or delivery changes.
   Test workload access separately.

For automation, see the [optional example for protected CI jobs](#verify-delivery-in-a-protected-ci-job).

## Watch and wait

Use `status --watch` to follow a named resource. Each line of JSON is a complete sample. A change to the
resource generation can appear in the stream. Replacing the selected UID ends the watch.

Use `check --wait` to evaluate a single assertion repeatedly. The first collection pins the UID and
generation. A backup check also pins the selected digest. A policy check pins the connection UID,
generation, and OpenBao cluster ID. A hold, changed selection or failed read stops the wait. The command writes
one final report. `waitResult` is `satisfied`, `stopped`, `timeout`, or `interrupted`.

The default `--poll-interval` is 2 seconds and the minimum is `100ms`. The default `--request-timeout` is
30 seconds per collection or submission. The default `--wait-timeout` is 2 minutes. At the deadline a
still-confirmed unmet check exits 2. A pending observation exits 3. A control wait never resubmits a patch.

## Text output

Text is the default. `✓` indicates success, `!` a warning, `✗` a failure, `?` an unknown result, and `•` a note.
Use `-v` on inspection commands to see more detail. Use `--version` for the CLI version.

With `--color auto`, a nonempty `NO_COLOR` disables styling, including bold and faint text. Use
`--color never` for plain text or `--color always` to force styling. JSON stays plain. Progress and
in-place watch refreshes appear only on styled terminals.

Copyable commands preserve the live selection and executable form. They quote arguments for POSIX shells.
Local kubeconfig paths, credentials, raw policy text, and provider messages stay out of JSON and bundles.
Offline diagnosis gives suggested checks without using archived metadata to generate live commands.

## Verify delivery in a protected CI job

This optional example checks an existing `platform-config/payments-read` policy on the namespaced
`default` connection in the root OpenBao namespace. Use Python 3.11 or later and trusted executables.
Complete steps 1–3 of the [delivery procedure](#gate-a-deployment-on-established-enforcement) first.

Have the job prepare three read-only files in a fresh private directory. These are example projections.
The job must authenticate each input, keep the approved selection independent of delivery and reject
superseded evidence through the decision. The script cannot authenticate files. Stop if you cannot
verify them. Turn tracing off. Keep the files out of logs, arguments, archives and untrusted jobs.

| File | Fields in addition to the common target fields |
| --- | --- |
| `review.json` | Approved `source`, `revision`, expected `issuer`, `spec`, `connectionUID`, integer `connectionGeneration` and OpenBao `clusterID` |
| `delivery.json` | Actual `source`, `revision`, authenticated `issuer`, `result` (`applied` on success) and `appliedAt` |
| `stored.json` | Independently read `spec` and start time of that read (`readAt`) |

Supply one JSON object per file. Each must identify the same `context`, kubeconfig cluster key
(`kubernetesCluster`), `namespace`, policy `name`, `uid` and integer `generation`. Pin the intended generation
in the review. Use the same repository identifier for `source` and full lowercase commit IDs for `revision`.
Include all effective fields in both `spec` objects. Use integer Unix seconds for both times. Take
`appliedAt` from the application event, even if you read the record later.

The example limits **recorded age** to 30 minutes at the decision. Clock uncertainty can make the actual
elapsed time longer. It assumes synchronized clocks with less than one second of total uncertainty.
The stored read and the reported comparison must start more than two seconds after application.
The CLI verifies both policy reads. Only the confirmation exposes the comparison start in this report.

For the plugin, replace `["kubebao"]` with `["kubectl", "kubebao"]`.
For a `match` check, set `requirement = "match"`. Keep the separate enforcement checks.

Confirm that all clocks use approved time sources, then run the example from the fresh private directory.

```sh
python3 -I - <<'PY'
import json, re, subprocess, sys, time
from calendar import timegm
from datetime import datetime
from pathlib import Path

cli = ["kubebao"]
requirement = "established"
second = 1_000_000_000
max_age = 1800 * second

def require(ok):
    if not ok:
        sys.exit(1)

def unique(pairs):
    data = dict(pairs)
    require(len(data) == len(pairs))
    return data

def decode(raw):
    return json.loads(raw.decode("utf-8"), object_pairs_hook=unique,
                      parse_constant=lambda _: sys.exit(1))

def same(a, b, fields):
    for key in fields.split():
        require(type(a[key]) is type(b[key]) and a[key] == b[key])

def stamp(value):
    whole, fraction = re.fullmatch(
        r"([0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2})(?:[.]([0-9]{1,9}))?Z", value
    ).groups("")
    return timegm(datetime.fromisoformat(whole).timetuple()) * second + int(fraction.ljust(9, "0"))

try:
    review, delivery, stored = (decode(Path(f"{name}.json").read_bytes())
                                for name in ("review", "delivery", "stored"))
    target = "context kubernetesCluster namespace name uid"
    binding = "connectionUID connectionGeneration clusterID"
    for key in (target + " source revision issuer connectionUID clusterID").split():
        require(isinstance(review[key], str) and review[key].strip())
    for key in ("generation", "connectionGeneration"):
        require(type(review[key]) is int and review[key] > 0)
    require(re.fullmatch(r"[0-9a-f]{40}([0-9a-f]{24})?", review["revision"]))
    require(review["namespace"] == "platform-config" and review["name"] == "payments-read")
    same(review, delivery, target + " generation source revision issuer")
    same(review, stored, target + " generation")
    require(set(delivery) == set((target + " generation source revision issuer result appliedAt").split()))
    require(set(stored) == set((target + " generation spec readAt").split()))
    require(set(review) == set((target + " generation source revision issuer spec " + binding).split()))
    require(delivery["result"] == "applied")
    applied, read = delivery["appliedAt"], stored["readAt"]
    require(type(applied) is int and type(read) is int)
    applied, read = applied * second, read * second
    now = time.time_ns()
    require(now - max_age <= applied and applied + 2 * second < read <= now)

    spec = review["spec"]
    require(spec == stored["spec"] and isinstance(spec["hcl"], str) and spec["hcl"].strip())
    require(set(spec) <= {"connectionRef", "name", "openBaoNamespace", "driftPolicy",
                          "initialSyncPolicy", "deletionPolicy", "hcl"})
    require(spec["connectionRef"] == {"kind": "OpenBaoConnection", "name": "default"})
    require(spec.get("name", "payments-read") == "payments-read" and spec.get("openBaoNamespace", "") == "")
    require(spec["driftPolicy"] == "Enforce" and spec["deletionPolicy"] == "Retain")
    require(spec["initialSyncPolicy"] in ("RequireAbsent", "RequireMatch", "Reconcile"))

    run = subprocess.run(cli + ["config", "check", "policy/payments-read", "-n", "platform-config",
                         "--context", review["context"], "--connection", "default",
                         "--require", requirement, "-o", "json"], capture_output=True)
    if run.returncode:
        sys.exit(run.returncode if run.returncode > 0 else 1)

    report = decode(run.stdout)
    require(report["schemaVersion"] == "v1" and report["command"] == "config check")
    require(report["requirement"] == requirement and report["resultCode"] == "satisfied")
    require(report["reason"] == "no_write" and report["target"]["apiGroup"] == "config.kubebao.org")
    require(type(report["exitCode"]) is int and report["exitCode"] == 0)
    require(report["established"] is True and report["missingEvidence"] == [])
    same(review, report["target"], target + " connectionUID")
    require(report["target"]["kind"] == "OpenBaoPolicy" and report["target"]["connectionName"] == "default")
    require(report["target"]["apiVersion"] == "config.kubebao.org/v1alpha1")
    same(review, report["selected"], "uid generation " + binding)
    policy, connection = report["policy"], report["connection"]
    same(review, policy, "namespace name uid generation")
    same(spec, policy, "driftPolicy deletionPolicy initialSyncPolicy")
    require(policy["connectionName"] == connection["name"] == "default")
    require(connection["uid"] == review["connectionUID"] and connection["clusterID"] == review["clusterID"])
    require(connection["namespace"] == review["namespace"])
    require(type(connection["generation"]) is int and connection["generation"] == review["connectionGeneration"])
    for item in (policy, connection):
        for key in ("observedGeneration", "readyGeneration"):
            require(type(item[key]) is int and item[key] == item["generation"])
        require(item["ready"] == "True" and item["freshness"] == "fresh")
    require(policy["path"] == "sys/policies/acl/payments-read" and policy["openBaoNamespace"] == "")
    first, login, last = report["collection"]
    for step, item in ((first, policy), (login, connection), (last, policy)):
        require(step["action"] == "get" and step["outcome"] == "collected")
        same(item, step, "namespace name uid generation")
    decision, comparison = policy["enforcement"], report["comparison"]
    require(decision["state"] == "Established" and decision["reason"] == "Verified")
    require(decision["policyUID"] == policy["uid"] and type(decision["throughGeneration"]) is int)
    require(decision["throughGeneration"] == policy["generation"])
    require(decision["connectionKind"] == spec["connectionRef"]["kind"])
    require(decision["connectionNamespace"] == connection["namespace"])
    same(policy, decision, "connectionName initialSyncPolicy")
    require(comparison["action"] == "None" and comparison["effectiveDriftPolicy"] == "Enforce")
    require(comparison["differingFields"] == comparison["unverifiedFields"] == [])
    for record in (decision, comparison):
        same(review, record, binding)
        same(policy, record, "path openBaoNamespace")
    login_time, policy_time = stamp(connection["collectedAt"]), stamp(policy["collectedAt"])
    start, end = stamp(report["startedAt"]), stamp(report["completedAt"])
    require(read <= start <= login_time <= policy_time <= end)
    require(applied + 2 * second < stamp(policy["readStartedAt"]) <= stamp(policy["lastSyncTime"]) <= policy_time)
    sync = stamp(connection["lastSyncTime"])
    now = time.time_ns()
    require(end <= now and now - max_age <= applied and now - max_age <= sync <= login_time)
except Exception:
    sys.exit(1)
PY
```

Exit 0 confirms the checked inputs and sampled establishment under these prerequisites.
On any failure, withhold the release. Exit 1 can occur before the CLI runs. First check the trusted
inputs and the fields this example validates. The script preserves nonzero CLI exits, including 3 for
incomplete evidence. Once you verify delivery, [review the enforcement check](config.md#verify-established-enforcement).
