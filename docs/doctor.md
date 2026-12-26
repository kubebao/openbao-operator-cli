# Diagnose a cluster

Start with [cluster status](status.md). If the cluster reports a problem or you need workload evidence,
confirm [read permissions](#permissions) and run doctor against the same selection.
Use these examples as alternatives. For the last command, you need an existing local support bundle.

`kubebao cluster doctor` collects Kubernetes evidence and maps shared diagnostic results into CLI findings.

```sh
kubebao cluster doctor prod -n security
kubebao cluster doctor prod -n security --verbose
kubebao cluster doctor prod -n security --output json
kubebao cluster doctor prod -n security --fail-on error
kubebao cluster doctor prod -n security --max-backup-age 48h
kubebao cluster doctor --bundle prod-support.tar.gz
```

The command accepts the [status](status.md) connection options and its native and legacy API adapters.
It does not mutate resources, collect logs, read Secrets, or contact OpenBao or cloud APIs. Local provider-text
projection is not implemented. [Support bundles](support-bundles.md) provide offline diagnosis.

## Investigate a result

1. If diagnosis exits 3, read the collection steps and coverage gaps with `-v`. A denied workload
   list leaves coverage incomplete even when the cluster itself was readable. Check the context and
   namespace with the owner before requesting access. Do not treat missing Pods in that report as deleted.
2. If diagnosis exits 2, inspect the affected resource and rule ID. Compare the condition generation
   with the selected object. Use `--fail-on error` only if warnings are acceptable for your task.
3. For exit 0, review the selected threshold. A complete report below that threshold can still contain
   findings. Use a [specific check](status.md#check-a-requirement) for an availability or backup assertion.

## Reads and association

The CLI resolves the named cluster with status collection, then declares these shared reads:

1. List StatefulSets in the selected namespace with `openbao.org/cluster=<name>`.
2. List Pods in that namespace with the same selector.
3. List snapshot restore candidates in that namespace without a selector.
4. GET the original named cluster again with the selected UID pinned.

The shared client verifies controller references and reserved UID metadata. Names and labels identify candidates only.
Pod membership requires the exact StatefulSet UID and a confirmed parent chain. A proven foreign chain is excluded from
target findings and population; conflicting or unconfirmed candidates limit coverage. Restore binding requires target
UID, execution target UID, or a request-UID-bound restore origin. A hold, operation ID, target name, or creation time
alone
does not prove ownership. Native recovery is unsupported. A migrated object is a separate group and UID; migration
annotations do not establish cross-group identity or restore association.

Missing, changed, deleted, replaced, or failed final target verification prevents current related-resource findings.
The original identity remains selected. A status-only resourceVersion change does not invalidate matching positive UID
and metadata generation. Verification does not establish an atomic snapshot.

Each kind allows 1,000 candidates, 100 per page, 16 requests, 16 MiB transferred and retained, and 8 MiB per response.
The related sequence shares a 64-request, 3,000-candidate, 48 MiB transfer/retention budget and reserves a final
verification request. The entire command shares the requested deadline, including the initial cluster read. A limit,
pagination loop, invalid envelope, inconsistent list version, or duplicate identity prevents complete collection.
Independent approved evidence remains available after another scope fails.

If a selected rule lacks evidence, the first line reports an incomplete diagnosis. A denied list
leaves the contents unknown. A successful empty list reports no candidates in the requested scope.
The resource tree identifies failed lists, including permission denials. Check the namespace and ask the
Kubernetes administrator for the missing list permission. A separate `cluster check --require available`
can succeed because it only needs the cluster report. It cannot verify workload or restore coverage.

## Rules and completeness

The linked shared client defines diagnostic behavior. Rule IDs remain stable; policies select rules, thresholds, and
the analysis reference time. No separate rule-set version is required.

| Rule | Selected interpretation |
| --- | --- |
| `KBAO-CLUSTER-001` | Current resource and Available-condition acknowledgement |
| `KBAO-CLUSTER-002` | Current-generation sealed-state observation |
| `KBAO-GENERATION-001` | Stale or inconsistent operator generation acknowledgement |
| `KBAO-CONDITION-001` | Recognized adverse operator conditions, named by type; read-replica conditions need configured read replicas |
| `KBAO-CONTROLLER-001` | Recorded workload or administrative controller errors |
| `KBAO-BACKUP-001` | Recorded consecutive backup failures |
| `KBAO-BACKUP-002` | Configured backups with no recorded successful completion |
| `KBAO-BACKUP-003` | Backup age exceeds `--max-backup-age`; excluded when the option is omitted |
| `KBAO-RESTORETEST-001` | Recorded failed restore test or a current blocked restore-test condition |
| `KBAO-UPGRADE-001` | Recorded rolling-upgrade failure |
| `KBAO-WORKLOAD-001` | UID-associated StatefulSet readiness and its generation |
| `KBAO-POD-001` | UID-associated Pod phase, condition acknowledgement, readiness, and population |
| `KBAO-RESTRICTION-001` | Positively reported pause, maintenance, restore holds, and active break glass |
| `KBAO-RESTORE-001` | UID-confirmed restore progress and a correlated held failure or unknown outcome |

Findings have canonical rule IDs, subject-specific stable IDs, references, structured severities, suggested checks, and
coverage limits. Library critical and error severities map to CLI `error`; warning and info retain their names. Separate
Pods and restore requests retain separate identities. Summaries come from the shared rule implementation.

The CLI policy excludes historical restore failures without a current correlated hold. In-progress confirmed requests
can produce informational findings. Pause, maintenance, and holds remain independent restrictions. Missing optional
controls do not prove that they are disabled. An unavailable restore API is incomplete evidence, not proof that restore
analysis is inapplicable. Pod condition acknowledgement is independent of cluster or StatefulSet acknowledgement.

Restore-test diagnosis reads `status.backup.restoreTest` from the cluster. The rule is excluded when the cluster reports
no backup configuration. A current blocked `Passed` condition raises a warning. Otherwise, an active reservation
suppresses the previous failed result. Missing or stale condition evidence
keeps coverage incomplete; a recorded failure can remain visible with incomplete coverage. A test result covers its
snapshot and disposable target only. It does not establish application recovery or current client availability.

A uniquely held disposable target can produce an informational restore finding while its cleanup retention period is
active, even when the reported phase and execution stage remain `Unknown`. This requires complete reads, confirmed UID
association, reported target application, a recorded successful execution result, and a valid positive retention period.
The CLI preserves the reported phase. This finding does not establish completed cleanup or end-to-end recovery.

Coverage is `evaluated`, `not_applicable`, or `insufficient_evidence` for the selected rules. The policy receives the
capture completion time as its analysis reference. Missing evidence can prevent complete evaluation while independent
confirmed findings remain visible. Integration-condition findings describe operator observations. The selected rules do
not independently validate tenant provisioning, backup/upgrade Jobs, TLS, networking, storage health, Events,
maintenance propagation, OpenBao transactions, or quorum safety.

Backup-age evaluation requires a positive duration such as `--max-backup-age 48h`. The CLI does not select the age rule
when this option is omitted. The policy still records the shared library's unused default duration in that case.
Configuration does not prove that backup storage or provider permissions work. The client implies a zero failure counter
only when the recorded success is at or after the last attempt, so the latest attempt succeeded. Other missing failure
counters remain unknown.

`EtcdEncryptionWarning=True` is an `info` finding. The operator sets it on every cluster because it cannot inspect the
API server's encryption configuration; the finding remains after encryption at rest is enabled.

## Output and process results

JSON contains the command envelope fields `schemaVersion`, `analysisTime`, `failureThreshold`,
`resultCode`, `exitCode`, `findings`, `coverage`, `evidence`, the selected shared `policy`, and each finding `id`.
The evidence envelope adds `normalizedEvidence`, containing every admitted candidate before association filtering,
including foreign candidates. These bounded, approved facts preserve collection counts and deterministic replay.
The legacy `related` view contains confirmed associations and metadata-only omissions. Provider messages and raw
resource configuration are excluded from both views.

Normalized evidence and policy can be serialized and evaluated with the shared analyzer without network access. Display
fields and command exit codes are not analysis inputs. The CLI keeps thresholds and process decisions in command
wrappers; the library and pure analysis report contain no command exit code.

`--fail-on` selects the lowest severity that fails the command: `info`, `warning` (default), or `error`. `none` disables
finding-based failure while retaining collection and evaluation failures.

- `0`: collection and selected analysis complete without a finding at the threshold.
- `1`: invalid input, configuration/output failure, or missing target.
- `2`: a confirmed finding meets the threshold.
- `3`: collection or selected evaluation is incomplete, including target verification failure.

Incomplete diagnosis takes precedence over findings. Reports go to standard output; nonzero process results also write
a short message to standard error. Exit code `1` prefixes it with `Error:`; findings and incomplete results do not.
Resource names and approved operational metadata remain in the evidence.

Text output starts with a verdict, severity counts, and rule coverage counts. Info findings count as notes. Findings are
ordered by severity. Each
shows the rule's check name and ID, the shared summary, and the suggested check. Live diagnosis adds a read-only
`kubectl describe` command for the first referenced resource. Commands retain the local kubeconfig selection and quote
arguments for POSIX shells. Offline diagnosis omits executable commands because captured context names cannot select a
trusted local connection. Condition findings are titled by condition type; live diagnosis suggests a `kubectl get` with
a
JSONPath that prints only that condition, including the operator's message, which kubebao does not project. Rules
without enough evidence are listed with the reasons; condition gaps name each `Unknown` or unacknowledged condition. A
resource tree shows the
cluster, its StatefulSets, their Pods, and restores. Placement follows recorded owner UIDs only; names and labels never
place a node. Offline reports have no tree because legacy related-resource projections are absent. `--verbose` adds
evidence references, container states, unverified candidates, every collection step, and a rule coverage table.

Offline results add `source: "bundle"` and retain the captured interval and analysis reference time. Live results use
`source: "live"`. Offline analysis uses the recorded policy and rejects Kubernetes options and `--max-backup-age`.
`--fail-on` and output options remain available. Legacy live display projections are absent from offline reports;
normalized evidence and diagnostic references remain available.

## Permissions

Doctor needs status's named-cluster GET and discovery access, plus namespace LIST on `apps/v1` StatefulSets, core `v1`
Pods, and restores in the selected API group. It grants no permissions and reads no Pod logs, exec sessions, Secrets,
container arguments, literal environment values, arbitrary annotations, restore source payloads, or authentication
references. No existing environment is required for the synthetic command tests.

## Validation and collection boundaries

A valid single non-StatefulSet controller reference excludes backup Job Pods from StatefulSet findings and population.
A contradictory known StatefulSet UID still limits coverage. Completed reads remain complete when associations are
unconfirmed; diagnostic completeness and exit-code precedence remain separate. Coverage retains every observed shared
insufficiency cause.

When normalized input fails validation, JSON includes an optional `validationPath`, and text identifies that field.
Rejected normalized captures are omitted. The field path contains no source values or provider errors. Kubernetes 1.34
and later are the qualification target; absent Ready-condition acknowledgement still prevents complete Pod evaluation.

## Read-only restore qualification

The [restore observation baselines](compatibility.md#restore-observation) cover specific installations.
A diagnosis can include earlier restore requests in the namespace. Check the target UID, owner references
and collection scope before attributing a finding to this cluster. If association remains unconfirmed,
retain the incomplete result. A reported restore phase cannot establish that an application can use the data.
