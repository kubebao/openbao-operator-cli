# Inspect OpenBao configuration

Use `kubebao config` to inspect namespaced `OpenBaoPolicy` and `OpenBaoConnection` resources in
`config.kubebao.org/v1alpha1`. These read-only commands work without an `OpenBaoCluster` or an export.
Only [adoption](adoption.md) needs an inventory. See [API compatibility](compatibility.md#api-groups).

Use the Configuration operator manual in `docs/guide/README.md` in the matching operator checkout for
resource creation, permissions in OpenBao and other resource kinds. The CLI cannot manage these resources.

## Find and inspect a resource

The examples use the Kubernetes namespace `platform-config`, connection `default` and a provisioning
example named `payments-read`. Check the current context first. You need `get` on each named resource.
Skip the lists if you lack `list` access. For the plugin, start each command with `kubectl kubebao`.

```sh
kubebao config list policies -n platform-config
kubebao config list connections -n platform-config
kubebao config status policy/payments-read -n platform-config
kubebao config status connection/default -n platform-config -v
kubebao config status policy/payments-read -n platform-config --connection default --watch
```

Use either the singular or plural resource name. For example, `config list policy` and
`config list policies` select the same resources. Use `policy/NAME` or `policies/NAME` with
`status`, `doctor`, or `check`. Both `connection/NAME` and `connections/NAME` work with
`status` and `doctor`. The `--connection` flag takes only the name. JSON retains the plural
command name for lists.

Each list reads only the selected kind. Use `-A` instead of `-n` for all namespaces. A list can retain
objects from earlier pages if a later page fails. An incomplete list exits 3. Only a completed list can
establish an empty scope. If a list rejects individual rows, inspect `excluded` for their names,
namespaces, and reasons. Excluded rows cannot establish a relationship to the selected connection.

If the initial named policy or connection is absent, the command exits 1. This includes an absent
policy selected by an adoption inventory. A missing referenced connection or a deletion after UID
selection leaves the assessment incomplete and exits 3. A list reads at most 16 pages and 1,000 candidates.
No command reads a Secret, uses `BAO_TOKEN`, probes OpenBao, or discovers lifecycle APIs.

Basic status reads just the named resource. A policy-only report shows the declared connection and any
reported comparison. The connection remains unchecked. To verify the target, add `--connection NAME`.
The CLI checks that the policy references that name in its own Kubernetes namespace before it gets the
selected connection. It then reads the original policy again with the same UID. See
[permissions](installation.md#permissions).

The header identifies the Kubernetes namespace and context. The OpenBao namespace and cluster ID identify
the remote target. An empty OpenBao namespace denotes the root. A previous cluster ID can remain visible
when a connection fails. Treat it as the last reported ID. Use `-v` to inspect UIDs, generation
acknowledgements, and collection scope.

Set `spec.driftPolicy` on each policy and use `deletionPolicy: Retain`. A connection default cannot
authorize enforcement. Removing the Kubernetes resource leaves the remote policy in place.

## Read the enforcement decision

Separate the following questions before changing a policy.

| Question | Evidence |
| --- | --- |
| What did the operator compare? | The action, target and read times. `None` describes a match at that read. |
| Which mode applies? | The policy declares `Observe` or `Enforce`. Mode alone cannot establish enforcement. |
| Has enforcement started? | Check the decision against the selected connection and both policy reads. |
| Can a workload use the policy? | Test allowed and denied operations with the intended identity separately. |

In `Observe`, a comparison grants no write authority. The `initialSyncPolicy` field records the intended first
action. It is optional in `Observe` and required in `Enforce`.
`RequireMatch` requires equal content and makes no activation write. `Reconcile` permits a
conditional change to a reviewed existing revision. `RequireAbsent` is for provisioning an absent target.
A `Create` or `Update` comparison alone never authorizes either operation.

If the decision is `Held`, stop the handoff. A later match, restart or repeated check cannot release it.
Inspect the target, generation, connection binding and audit history. If a policy disappeared,
inspect the audit trail and review provisioning separately. The controller does not recreate it.
For an expiring or expired policy, preserve the deadline and review access with the owner in `Observe`.
If a write outcome is uncertain, check the audit trail before starting a new review. A receipt can predate
the current binding. Never infer writer identity or a successful handoff from matching content.

A complete status read returns 0 even for a hold. `--watch` polls the selected UID
and, if selected, the connection UID. It can show later generations of those objects. A failed read,
deletion, or replacement stops the watch. Each JSON line contains one sample. Polling can miss transitions.

## Diagnose a connection

```sh
kubebao config doctor connection/default -n platform-config
kubebao config doctor connection/default -n platform-config --dependents
kubebao config doctor policy/payments-read -n platform-config --connection default --fail-on error
```

Doctor normally reads only the named resource. A selected connection on a policy adds the same verification
reads as status. If Kubernetes denies a read, check the selected context, namespace, and read permissions.
If the operator reports `Ready=False`, inspect the reason and the named resource's Ready message locally.
The message can contain provider details. Review it before sharing. A failed connection check alone
cannot identify a failed credential.

Use `--dependents` on a connection to add a bounded policy LIST in its namespace. The report separates
policies with a current UID binding from those that reference the same name without enough evidence.
It omits policies that name other connections. Unverified bindings or incomplete reads leave diagnosis
incomplete. Confirmed findings remain visible. A held policy blocks diagnosis even with `--fail-on none`.
Rule IDs and [failure thresholds](output.md#exit-codes)
are stable inputs for scripts.

## Check the applied policy

Use `--require match` to check the applied policy in its current mode. For a release, go to
[Verify established enforcement](#verify-established-enforcement).

### Check a new name in Observe mode

For a new policy, confirm who can use the name and verify the target with the owner. Set the shell
variable `REVIEWED_CONTEXT` to the verified Kubernetes context. The caller needs
[get permissions](installation.md#permissions) on the policy and connection.

```sh
kubebao config check policy/payments-read -n platform-config --context "${REVIEWED_CONTEXT:?Set REVIEWED_CONTEXT}" \
  --connection default --require match
```

With `Observe` and `initialSyncPolicy: RequireAbsent`, expect `Create` and exit 2 when the target is absent.
Stop if the name is occupied, even if the existing policy matches. Follow the operator procedure for
approval and activation through Git.

### Verify established enforcement

Before release, [verify delivery and the stored spec](output.md#gate-a-deployment-on-established-enforcement).
Run this check only after delivery of the approved `Enforce` generation. Set the shell variable
`REVIEWED_CONTEXT` to the verified Kubernetes context for that delivery. The caller needs
[get permissions](installation.md#permissions) on the policy and connection. For the plugin, replace
`kubebao` with `kubectl kubebao`.

```sh
kubebao config check policy/payments-read -n platform-config --context "${REVIEWED_CONTEXT:?Set REVIEWED_CONTEXT}" \
  --connection default --require established --wait --wait-timeout 2m --poll-interval 2s -o json
```

Exit 0 confirms verified enforcement for the selected generation. An observed match cannot satisfy this
requirement. An earlier generation can still pass while a new manifest awaits delivery.

### Interpret the check result

| Exit | Result | What to check |
| --- | --- | --- |
| 0 | `satisfied` | The verified target matches. In `Enforce`, the check also requires verified establishment. |
| 2 | `unmet` | Inspect the reported difference. `Create` means absent and `Update` means the text differs. |
| 3 | `blocked` | Review the hold reason, original binding and latest comparison with the owner. |
| 3 | `incomplete` | Inspect `reason`, `missingEvidence`, and collection steps. |

If the operator reports a failed request or verification, the check can return `Incomplete` with a
confirmed failure. Review the finding and its suggested action. A `Blocked` check reports an enforcement
hold. Both results exit 3.

The check requires both policy reads and the connection read to acknowledge the current generations in
status and in their `Ready` conditions. It checks both sync times, connection UID and generation, OpenBao
cluster ID, OpenBao namespace, canonical policy path, and effective mode. The comparison must agree on
both policy reads. An unverified input cannot establish a match.

In `Observe`, the operator reports differences without correcting them. Compare the applied generation
with Git history and check other writers. The comparison alone cannot tell you which side changed.
Do not enable `Enforce` while another writer manages the policy.

During `config status policy/NAME --connection NAME --watch`, text output can show when the same
generation previously matched the same target. This requires an earlier verified match in this
watch and a later sync reporting drift. An incomplete verification or a change to the generation or
binding clears that history. A single report cannot establish an earlier match. JSON lines describe
individual samples.

When present, `problem` identifies the source, stage, and code of a current failure. For example,
`OpenBao/Compare/Forbidden` concerns the initial comparison. `OpenBao/Write/Forbidden` concerns the write.
`OpenBao/Verify/Forbidden` concerns verification. A successful write can precede a failed verification.

The optional `readStartedAt` and `lastSyncTime` bound the reported comparison. A policy can retain an earlier
sync time while verification is pending. The optional `lastWrite` records the last acknowledged mutation,
including its original target. It can refer to an earlier generation or connection. It cannot establish
a previous match, count writes, or verify current content.

Use `--wait` only for a retryable observation. A held decision stops the wait. A failed confirmation
cannot reuse an earlier match. A changed UID, generation, or selected cluster ID ends the wait.
See [check deadlines](output.md#watch-and-wait).

`--max-age` defaults to 30 minutes for the policy and connection syncs. A condition transition cannot
refresh a sync. `--request-timeout` defaults to 30 seconds for the whole sample. Check the policy sync
time and age in the summary against the time of the incident. A change after that sync can go undetected
until the operator publishes another comparison. Polling Kubernetes does not trigger reconciliation.
A retained sync time alone cannot establish a match. Verify application access, operator write access,
and writer retirement separately.

For an existing policy and an export inventory, follow [the adoption procedure](adoption.md).
Use [JSON and exit codes](output.md) to automate a check.
