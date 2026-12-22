# Plan and observe cluster controls

Pause, resume, maintenance and restart can change an `OpenBaoCluster`. A pause affects lifecycle reconciliation.
It does not stop OpenBao or suspend policy enforcement. To investigate a cluster without making a change,
use [status](status.md) or [doctor](doctor.md).

If you already have a saved request, [continue observation](#continue-observation). Do not submit a new
request to resume a wait.

## Review a change

1. Confirm the intended cluster, context, namespace, API group and UID. Check [permissions](#output-and-permissions)
   and the [operator baseline](compatibility.md#operator-capabilities). For example, inspect the native API.

   ```sh
   kubebao cluster status prod -n security --context production --api-group kubebao.org -v
   ```

2. Review the impact with the cluster owner. Use a server dry run to check a proposed change.
   This example requests a dry run for a rolling restart.

   ```sh
   kubebao cluster restart prod -n security --context production --api-group kubebao.org --dry-run -o json
   ```

   Look for `dry_run_accepted`. Stop on a restriction or rejection. A dry run neither reserves the target
   nor saves a request. The live command reads the cluster again.

The commands accept the [status connection options](status.md). Select `--api-group kubebao.org` or
`--api-group openbao.org` when both APIs are served. Selection remains bound to that group and UID through submission
and observation. A migrated object with a different UID or API group is a different target.

## Submission

After approval, select a single operation. `cluster pause`, `cluster resume`, `cluster maintenance enable`,
`cluster maintenance disable` and `cluster restart` each target one named cluster. See the
[command reference](commands.md) for flags. The CLI guards the JSON Patch with the selected UID, resource
version and generation. Include a new `--request-file` path to retain the plan before submission.

`pause` sets only `spec.paused=true`; `resume` sets it to `false`. Maintenance enable and disable set only
`spec.maintenance.enabled`. An absent maintenance object is created with that field. Other configuration, maintenance
settings, recovery holds, and annotations remain unchanged.

Kubernetes authorizes the patch and evaluates admission rules on the resulting object. Named `get` and `patch`
permissions can be sufficient for the API request while admission still rejects an existing field. For example, a
cluster that already declares a custom plugin command can require the delegated `usecustomexecutables` verb on
that named `openbaoclusters.kubebao.org` resource, even for a pause request. Keep this permission out of default
control roles. Ask the platform owner to review the existing fields, admission policy, and delegation.

The CLI reports HTTP 422 as `invalid`. The status alone cannot distinguish an admission or validation rejection
from a failed JSON Patch test after a concurrent change. Run `kubebao cluster status prod -n security -v` with
the same context and API group to inspect the target. Review the UID, resource version, and generation with the
platform owner before deciding on another request. The CLI never refreshes a stale plan and resubmits it.

`--dry-run` sends `dryRun=All` to the API server. `dry_run_accepted` describes a hypothetical result and does not establish
that configuration persisted. It cannot be combined with `--wait` or `--request-file`.

`accepted` means the API returned the requested value for the bound target. It does not establish that the operator
observed the change. `unknown` means the response cannot establish whether the request persisted. Read the selected
target before deciding on another action. The CLI never retries a mutation, rolls it back, or switches API groups.
With `--wait`, an unknown submission can be followed by read-only assessment. Its original `unknown` classification
remains in the submission result even if later evidence reports the requested state.

## Rolling restart

`restart` writes one new RFC 3339 timestamp to `spec.runtime.restartAt`. It preserves other runtime fields and creates
an absent or null runtime object when needed. The operator propagates the marker and manages the rollout. The CLI does
not delete Pods or change pause, maintenance, restore holds, or upgrade strategy.

Both `spec.upgrade.strategy` and `status.acceptedUpgradeStrategy` must report `RollingUpdate`. An accepted
default does not establish a missing request. Check both fields in the blocked report or run
`kubebao cluster status prod -n security -v`. The operator must also acknowledge the current cluster generation.

Pause, a restore hold, an operation lock, active or unconfirmed break glass, and Blue/Green state prevent submission.
The report lists each restriction in `blockers` and shows the requested and accepted values in `strategy`.
Maintenance remains unchanged. The CLI never removes a restriction to start a restart.

With `--wait`, the CLI reads bounded namespace StatefulSet and Pod lists and verifies the original cluster again.
Observation requires UID-confirmed ownership, complete fresh reads, exact expected pool populations, the requested
marker on each StatefulSet template and live Pod, converged StatefulSet revisions and replica counts, and current
Running/Ready Pods. A configured zero read-replica pool requires its StatefulSet and no live Pods. A positive
`minReadySeconds` also requires the StatefulSet's available replica count to match its desired count.

During a rolling update, the operator can lower `spec.updateStrategy.rollingUpdate.partition` in stages. For
example, a three-voter StatefulSet can report 3, 2, 1, then 0. A positive partition yields
`restart_partition_pending`. The marker can already be configured while the rollout remains unconfirmed.
With `--wait`, the CLI keeps reading until the deadline. A zero or absent partition still requires all the
ownership, revision, population, and readiness checks above.

If the partition stays positive, inspect the operator and StatefulSet rollout. Use
`kubebao cluster observe --request-file prod-restart.json --wait` to continue a saved request. Leave the partition
under operator control. Do not submit a second restart to continue verification. A timeout ends observation with
exit 3. An unsupported StatefulSet strategy such as `OnDelete` blocks verification. Missing or invalid evidence
cannot establish convergence.

JSON includes the typed restart `plan`, the original `submission`, and optional `assessment` and `assessmentPolicy`.
`configured` records the requested cluster marker; `operatorObserved` records current workload convergence. Text prints
these as the submission, "Marker configured", and "Rollout converged". An `unknown` submission remains `unknown` even when a later read
confirms convergence. The marker is generated once and is never refreshed or resubmitted during waiting.

Observed convergence does not attribute Pod replacement to this request or prove serving health, Raft quorum, or
end-to-end application availability. Operator runtime qualification uses a disposable local cluster; it does not
establish HA or production operation.

After the API accepts a restart, the operator can still be processing the new cluster generation.
If the wait stops during this interval, `generation_unconfirmed` identifies the missing acknowledgement.
The recorded assessment can also contain `restart_blocked` because the guard requires that acknowledgement.
This pair alone does not establish another restriction. Use the saved request to continue observation.

## Observation

`--wait` collects later evidence for up to two minutes. Configure the duration with `--wait-timeout` and the two-second
poll delay with `--poll-interval` (minimum `100ms`). Each collection and submission has its own 30-second
`--request-timeout`; the remaining wait deadline also bounds observation requests. Cancellation stops observation and
does not undo a submitted change.

Pause observation needs current resource and `Available` condition acknowledgement. Pausing needs
`Available=Unknown` with reason `Paused`. Resuming needs an evaluated condition with another reported reason. A resumed
cluster can remain unhealthy. Pause acknowledgement does not prove that already-started Jobs or OpenBao processes stop.

Maintenance observation adds namespace StatefulSet and Pod LISTs with `openbao.org/cluster=<name>`, then verifies the
original cluster again. The shared client confirms UID ancestry and checks maintenance annotations on every current
workload. A complete stable voter pool and any configured read-replica pool are required, including a configured
zero-replica read pool. Settled blue/green topology requires consistent `Idle` and stable-revision evidence. Active
transitions, incomplete reads, or unknown associations prevent verified propagation. Restore requests are not read.

A maintenance change can be accepted while reconciliation is paused. The command reports
`maintenance_propagation_blocked_paused`; a wait reports blocked observation. It never resumes the cluster. To apply
both controls, enable and verify maintenance before pausing. Resume and disable maintenance are separate actions.
Workload reads are skipped when pause evidence already prevents propagation assessment.

## Save a restart request

The following example **submits a real restart**. Run it once, only after approval. Replace `./config`
with the original trusted kubeconfig file and confirm the target. For a restart already in progress, skip
to [continue observation](#continue-observation).

Add `--request-file FILE` to a control command to save its original plan before submission. The command creates a
mode-0600 file and refuses to overwrite any destination. If saving fails, it submits nothing. The file contains the
approved target identity, concurrency fields, and requested value or restart marker. It contains no kubeconfig,
credentials, endpoint, provider message, or submission result. A saved file records intent; it does not prove that the
API request was sent or accepted. Treat the file as local operational metadata.

```sh
kubebao cluster restart prod -n security --kubeconfig ./config --context production \
  --api-group kubebao.org --request-file prod-restart.json --wait --wait-timeout 5m
```

Check the submission outcome and the observed rollout separately.
If the wait ends early, keep the request file.

## Continue observation

After an interruption, timeout or unknown submission outcome, select the original kubeconfig and context.
Use the saved request file with the same cluster endpoint. This command makes read-only requests.

```sh
kubebao cluster observe --request-file prod-restart.json --kubeconfig ./config --context production --wait
```

`observe` performs one assessment by default. `--wait` polls until observation succeeds, becomes blocked, or reaches
`--wait-timeout`. It reuses the original plan, UID, and restart marker. It never submits a PATCH, creates a new marker,
or resumes reconciliation. Namespace and API group come from the plan. Any supplied `--namespace` or `--api-group`
must match. Select the original kubeconfig cluster and endpoint through the normal connection options. A different
cluster origin is rejected before a target read. Replacement UIDs stop observation before workload reads.

The file must use `kubebao-control-request/v1`, contain exactly one validated control or restart plan, and be a regular
file of at most 32 KiB. Links, special files, duplicate keys, unknown fields, invalid intent, and trailing JSON are
rejected before kubeconfig loading. Full command reports and support bundles are not request files. Dry-run commands
cannot create request files. Without a saved original plan, inspect current status before deciding on another action.

Observation confirms the current requested configuration and operator or workload evidence. It cannot reconstruct
missed transitions, establish the original submission outcome, or attribute the current state to that request. It does
not change the saved file. JSON reports set `readOnly: true` and omit `submission`. Exit `0` means the requested state
is observed; exit `3` means it remains pending, blocked, or unconfirmed. Invalid input or a connection identity mismatch
returns exit `1`. The original mutation's unknown outcome remains unknown.

## Output and permissions

Text and JSON distinguish submission from assessment. Text starts with a verdict, explains the result in plain
language, and suggests a follow-up command for the same target. Copyable commands preserve the resolved kubeconfig
file precedence, exact context, namespace, and selected API group. Paths are absolute and arguments use POSIX shell
quoting. Multiple kubeconfig files use an `env KUBECONFIG=...` prefix. Unsafe or redacted local metadata suppresses the
command. Connection arguments remain process-local and are excluded from JSON and support bundles.

A maintenance change that is blocked by pause suggests an explicit `kubebao cluster resume` and never performs it. While
`--wait` polls, a transient progress line on an interactive standard error shows the elapsed time and pending reasons.
It is not written to pipes or files. JSON uses command schema `v1` with `target`, `plan`, `submission`,
optional `assessment` and `assessmentPolicy`, `collection`, `warnings`, `resultCode`, and `exitCode`. Assessment policy
records the analysis reference time and bounds. Plans contain approved identity and
concurrency fields. Provider messages, raw Kubernetes resources, transport errors, and credentials are excluded.
The assessment separates requested configuration from operator observation. Observed state does not attribute a
change to this request or prove that another operation has stopped.

- `0`: API acceptance, server dry-run acceptance, or confirmed observation.
- `1`: invalid input, configuration or output failure, ambiguous API selection, missing target, or API rejection.
- `3`: incomplete collection, unsafe evidence, unknown submission without verified later state, blocked observation,
  replacement or deletion, cancellation, or an expired wait.

Controls require named-resource `get` and `patch` on `openbaoclusters` in the selected API group and namespace, plus
access to its discovery endpoint. Automatic selection reads both declared discovery endpoints and requires an
unambiguous result. Maintenance and restart waits also need namespace `list` on StatefulSets and Pods. Pause and resume waits need
only the named cluster read. `observe` requires only these reads; it does not require `patch`. Its saved API group
skips discovery. No Secret, Pod log or exec, OpenBao, or cloud API access is added.

The shared client owns public projections, guarded submission, and pure assessments. The CLI owns credentials, API
selection, polling, output, and exit codes. See [compatibility](compatibility.md) for validated versions and limits.
