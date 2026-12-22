# Observe one OpenBao cluster

Use the optional CLI to inspect an existing lifecycle cluster. You do not need the configuration
operator. Confirm the current context and [read permissions](#permissions). The examples use cluster
`prod` in namespace `security`. Replace these names and the context with your selection.

1. Read the cluster without changing it. The standalone and plugin commands below are equivalent.

   ```sh
   kubebao cluster status prod -n security --context production
   kubectl kubebao cluster status prod -n security --context production
   ```

2. Confirm the context and cluster identity before interpreting the latest status. Add `-v` for generation
   details or `--watch` to poll. Use [doctor](doctor.md) for workload evidence.
3. [Check a requirement](#check-a-requirement) before using a result in automation. Availability can be
   current while a restart is still in progress. To check a specific restart,
   [observe its saved request](controls.md#continue-observation).

Kubeconfig loading, context and namespace selection, credential plugins, rendering, and process results belong to the
CLI. The shared client owns projections, bounded reads, generation acknowledgement, and diagnostic interpretation.
The supported API adapters are `kubebao.org/v1alpha1` and
`openbao.org/v1alpha1`. API discovery does not qualify an operator release. Automatic
selection discovers both declared APIs and selects only an unambiguous served cluster API. If both APIs are served,
use `--api-group kubebao.org` or `--api-group openbao.org`. Explicit selection queries only that discovery endpoint.
Denied, malformed, or failed discovery remains incomplete and does not select another group.

## Evidence

The default view includes versions, replicas, availability, independent resource and condition acknowledgement,
restrictions, and reported operational facts. Compare the requested and accepted upgrade strategies
before a restart. Either can be missing. A finding or a gap in rule coverage alone does not fail status.
`--verbose` adds the resource version, structured reasons, field references, transition times, and
interpretation limits. Provider messages are excluded from text, verbose, and JSON output. Message fields
remain empty for layout compatibility. A separate local-text projection policy is not implemented.

Text output starts with a verdict derived from the attention entries: no issues reported, needs attention, or checks
that
lack evidence. Info attention entries are listed as notes and do not change the verdict. Attention entries carry a
`severity` in JSON. It never reports health that the operator did not report. Values follow in Cluster, Controls, and
Operations sections. The default view omits optional fields that the operator does not report, such as an absent
restore hold or operation lock; `--verbose` shows every field, a conditions table, and the collection steps.
Timestamps show their age relative to collection time.

Normalized evidence distinguishes missing values from malformed values. The inspected adapter can interpret documented
zero
omission for ready replicas after current resource acknowledgement. An omitted backup failure counter is implied zero
only when the recorded success is at or after the last attempt; otherwise it remains unknown.
A matching resource generation does not acknowledge every condition. Missing, stale, and inconsistent condition
acknowledgement cannot establish a current finding. Collection time and transition time are separate; neither proves a
recent operator heartbeat. Service-registration labels are not independent health probes.

Status reads no Pods, StatefulSets, Jobs, Events, or restore requests. Maintenance is requested configuration;
annotation
propagation stays `not_collected`. A restore hold is a restriction. Legacy `status.restore` fields do not establish
current restore progress.

When backup status is reported, `observation.backup.restoreTest` shows the last completed outcome, its finish time,
and whether the operator reports an active test reservation. The snapshot comparison is `same`, `different`, or
`unknown`. It compares the latest backup digest with the digest targeted by the completed test. Missing or invalid
digests give `unknown`. A matching digest can accompany a failed test.

## Check a requirement

```sh
kubebao cluster check prod -n security --require available
kubebao cluster check prod -n security --require latest-backup-tested
kubebao cluster check prod -n security --require available --wait --wait-timeout 2m -o json
```

Both checks use the same named cluster read as status. Neither lists workloads or initiates a backup or restore.

| Requirement | Satisfied · exit 0 | Unmet · exit 2 | Incomplete · exit 3 |
| --- | --- | --- | --- |
| `available` | Status and the `Available=True` condition acknowledge the current generation. | Both acknowledge it and `Available=False`. | The condition is absent, unknown, stale, or lacks a current acknowledgement. |
| `latest-backup-tested` | The last completed test passed on the latest reported snapshot. | The test failed or ran on a different snapshot, with valid identities and a known outcome. | Either digest is absent or invalid, or the completed outcome is unknown. |

Three ready voters cannot replace a current `Available` condition. A completed restore test must identify
the same full digest as the latest backup. Object names, timestamps, and digest prefixes cannot establish
that match. An active reservation does not replace the completed result. Backup age, current serving health,
and application recovery each require separate evidence.

A [bounded wait](output.md#watch-and-wait) pins the UID and generation. If the selected backup digest
changes, the check stops with exit 3. Inspect the new snapshot before starting another check.

## Watch and limits

Watch mode polls the selected UID and API group without rediscovery. Deletion, replacement, or failed collection stops
the command. A replacement is identified by the collection outcome; its status is not returned as the selected resource.
Each JSON line is a complete command report. Polling can miss intermediate states and is not event history. Ctrl+C stops
a watch without changing cluster state. The default interval is two seconds; the minimum is `100ms`.
On a styled terminal, watch redraws a text report with the interval and refresh time. Plain text, piped
output, and JSON append one complete report per collection.

One attempt has a 30-second deadline, configurable with `--request-timeout`. Each response is bounded to 8 MiB.
Redirects are rejected. Reads do not retry or fall back to another API group. Provider response bodies and errors do not
enter output.

## JSON and process results

The command envelope retains `schemaVersion: "v1"`, `resultCode`, `exitCode`, collection times, `target`, `observation`,
and `collection`. It includes `normalizedEvidence`, a shared capture containing approved typed facts and
actual collection outcomes. Display projections are mappings; diagnostic rules do not reinterpret them. Process exit
codes exist only in command envelopes, outside normalized evidence and pure analysis.

Collection steps retain the legacy `collected` label for successful reads. Bounded failures use outcomes such as
`denied`, `timeout`, `cancelled`, `invalid`, `partial`, `limit_reached`, and `repeated_continue_token`. HTTP 401 and 403
both
map to normalized `denied`. Missing targets and unavailable APIs remain distinct. Normalized collection records use
the shared library's outcome names and retain scope and interval details.

- `0`: collection completed, including unhealthy or uncertain operator state.
-  `1`: invalid input, configuration or output failure, missing target, ambiguous discovery, or unsupported API-group
  selection.
- `3`: collection is incomplete, the selected UID disappeared or changed, or a resource cannot be projected.

Reports go to standard output. A nonzero result also writes a short result message to standard error; exit code `1`
prefixes it with `Error:`, and exit code `3` does not, because the report already describes the result. Input and
kubeconfig failures produce no status report. Version output has a separate JSON contract.

## List clusters

`kubebao cluster list` lists OpenBaoClusters in the selected namespace. `--all-namespaces` (`-A`) lists every namespace.
The
command uses the same API selection as status, then one bounded LIST of at most 1,000 clusters in 16 pages. Each listed
cluster uses the same rules as `kubebao cluster status`. The `ATTENTION` column shows issues and evidence gaps.
A dash means neither was reported. Use status or JSON for informational findings such as the etcd encryption
advisory. Rows are sorted by namespace and name. The suggested command selects the first row with an issue
or evidence gap, if any. The command reads no Pods, StatefulSets, or restores.

`LAST BACKUP` shows the age of the last reported backup at collection time. It shows `unknown` for a
missing, invalid, or future timestamp. Use `-v` for UIDs and collection steps. Narrow terminals combine
pause and maintenance in `CONTROLS`. A question mark indicates missing control evidence. If a row
cannot fit, the CLI stacks its fields and preserves the full names.

JSON uses `schemaVersion: "v1"` with `resultCode`, `exitCode`, collection times, `target`, `allNamespaces`, `clusters`,
and `collection`. Each cluster has `namespace`, `name`, `uid`, `observation`, and an optional `validationPath` when its
normalized evidence was rejected. Normalized evidence is not included; use `status` for one cluster's full report.

- `0`: the list completed, including an empty list.
- `1`: invalid input, configuration or output failure, ambiguous discovery, or no served OpenBaoCluster API.
- `3`: the list is incomplete, for example after a denied or limited read. Clusters that were read are still shown.

List requires `list` on `openbaoclusters` in the selected namespace, or cluster-wide with `--all-namespaces`, plus the
discovery access that status needs. Shell completion of cluster names uses the same namespaced read.

## Permissions

Status requires named-resource `get` on `openbaoclusters` in the selected API group and namespace, plus access to its
`/apis/<group>/v1alpha1` endpoint. Automatic selection queries both declared discovery endpoints. It requires no
`list`, `watch`, Pod log or exec, Secret access, roles, port forwarding,
or OpenBao/cloud API access. Watch mode uses the same permissions as one read.

When normalized input fails validation, JSON includes an optional `validationPath`, and text identifies that field.
The rejected normalized capture is omitted. Source values and provider errors are not included in the validation
message.
HTTP 410 and 429 remain distinct shared `expired` and `rate_limited` outcomes; they produce incomplete status results.
