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

Use this example in a shell with `jq` after confirming the context and delivered generation. It checks
the applied `payments-read` policy. A list or status report cannot satisfy this gate. Preserve the command’s
exit code before reading JSON. Reject a missing, malformed or unexpected success report.

```sh
(
  report=$(mktemp) || exit 1
  trap 'rm -f "$report"' EXIT
  result=0
  kubebao config check policy/payments-read -n platform-config --connection default \
    --require established -o json > "$report" || result=$?
  if test "$result" -ne 0; then
    exit "$result"
  fi
  jq -se 'length == 1 and (.[0] |
    .schemaVersion == "v1" and .command == "config check" and
    .requirement == "established" and .resultCode == "satisfied" and
    .exitCode == 0 and .established == true)' "$report" >/dev/null || exit 1
)
```

Exit 0 confirms a matched, established decision for the sampled target. Test application access separately.
Exit 1 includes local validation failures in this script. Exit 2 reports a difference. For exit 3, inspect
the incomplete or blocked result before retrying. A hold requires a new review.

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
