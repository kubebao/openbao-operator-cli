# Inspect OpenBao configuration

Use `kubebao config` to inspect namespaced `OpenBaoPolicy` and `OpenBaoConnection` resources in
`config.kubebao.org/v1alpha1`. These read-only commands work without an `OpenBaoCluster` or an export.
Only [adoption](#adoption-requirements) needs an inventory. See [API compatibility](compatibility.md#api-groups).

## Find and inspect a resource

```sh
kubebao config list policies -n payments
kubebao config list connections -n payments
kubebao config status policy/payments-read -n payments
kubebao config status connection/default -n payments -v
kubebao config status policy/payments-read -n payments --connection default --watch
```

Each list reads only the selected kind. Use `-A` instead of `-n` for all namespaces. A list can retain
objects from earlier pages if a later page fails. An incomplete list exits 3. Only a completed list can
establish an empty scope. A list reads at most 16 pages and 1,000 candidates. No command reads a Secret,
uses `BAO_TOKEN`, probes OpenBao, or discovers lifecycle APIs.

Basic status reads just the named resource. A policy-only report shows the declared connection and any
reported comparison. The connection remains unchecked. To verify the target, add `--connection NAME`.
The CLI checks that the policy references that name in its own Kubernetes namespace before it gets the
selected connection. It then reads the original policy again with the same UID. See
[permissions](installation.md#permissions).

The header identifies the Kubernetes namespace and context. The OpenBao namespace and cluster ID identify
the remote target. An empty OpenBao namespace denotes the root. A previous cluster ID can remain visible
when a connection fails. Treat it as the last reported ID. Use `-v` to inspect UIDs, generation
acknowledgements, and collection scope.

A policy's `spec.driftPolicy` overrides `spec.defaultDriftPolicy` on the connection. When both are absent,
the operator defaults to `Enforce`. The report identifies the mode source as `resource`, `connection`,
`operator_default`, or `unknown`. Without a connection read, the CLI cannot resolve an inherited default.
Check `spec.deletionPolicy` separately. Removing an `Observe` policy with `Delete` can request deletion of
the remote policy.

A complete status read returns 0 even if the operator reports a fault. `--watch` polls the selected UID
and, if selected, the connection UID. It can show later generations of those objects. A failed read,
deletion, or replacement stops the watch. Each JSON line contains one sample. Polling can miss transitions.

## Diagnose a connection

```sh
kubebao config doctor connection/default -n payments
kubebao config doctor connection/default -n payments --dependents
kubebao config doctor policy/payments-read -n payments --connection default --fail-on error
```

Doctor normally reads only the named resource. A selected connection on a policy adds the same verification
reads as status. A failed connection check can indicate a login or health-read problem. The condition alone
cannot identify a failed credential.

Use `--dependents` on a connection to add a bounded policy LIST in its namespace. The report separates
policies with a current UID binding from those that reference the same name without enough evidence.
It omits policies that name other connections. Unverified bindings or incomplete reads leave diagnosis
incomplete. Confirmed findings remain visible. Rule IDs and [failure thresholds](output.md#exit-codes)
are stable inputs for scripts.

## Check the applied policy

```sh
kubebao config check policy/payments-read -n payments --connection default --require match
kubebao config check policy/payments-read -n payments --connection default --require match \
  --wait --wait-timeout 2m --poll-interval 2s -o json
```

First confirm that GitOps delivered the intended generation. The check covers the specification currently
applied to Kubernetes. A previous generation can still match while a new manifest awaits delivery.

| Exit | Result | What to check |
| --- | --- | --- |
| 0 | `satisfied` | The comparison reports `None` with empty differing and unverified field lists for the verified target. |
| 2 | `unmet` | `Create` means the policy is missing. `Update` means policy text differs. Text differences alone cannot establish a permission change. |
| 3 | `incomplete` | Inspect `reason`, `missingEvidence`, and the collection steps. The operator might still be publishing a comparison. |

The check requires both policy reads and the connection read to acknowledge the current generations in
status and in their `Ready` conditions. It checks both sync times, connection UID and generation, OpenBao
cluster ID, OpenBao namespace, canonical policy path, and effective mode. The comparison must agree on
both policy reads. An unverified input cannot establish a match.

The operator can report `Ready=True` after writing a policy while its comparison is still absent. Older
custom resource definitions can omit the same field. `Ready` and condition messages alone cannot establish
a match. Use `--wait` for a pending comparison. Each sample repeats the complete read sequence without
submitting writes. A failed confirmation cannot reuse an earlier match. A changed UID, generation, or
selected cluster ID ends the wait. See [check deadlines](output.md#watch-and-wait).

`--max-age` defaults to 30 minutes for the policy and connection syncs. A condition transition cannot
refresh a sync. `--request-timeout` defaults to 30 seconds for the whole sample. A match does not prove
that another writer stopped, the operator has write access, or an application can use the policy.

## Adoption requirements

Use `kubebao config adoption compare` to inspect the action the operator reports under enforcement.
Use `kubebao config adoption verify` to require a matching comparison in a selected effective mode.
Both commands assess the applied specification. They cannot preview unapplied Git changes, reserve remote
state, or prove that a write occurred.

- Select one `OpenBaoPolicy` with `deletionPolicy: Retain` and a namespaced `OpenBaoConnection`. The operator and
  custom resource definitions must support `status.comparison` on the policy and `status.lastSyncTime` on both
  resources. Set `spec.driftPolicy` on the policy or `spec.defaultDriftPolicy` on the connection. The assessment
  requires a declared mode and a matching `effectiveDriftPolicy`.
- Supply a regular JSON file of at most 64 KiB from a selected `openbao-config export --inventory --policy` run.
  Point `--inventory` directly at the file. The CLI rejects symbolic links.
  The supported schema is `config.kubebao.org/export/v1alpha1`. The file must contain one complete mapping without
  skips, omissions or failed reads. Use the export as written. Extra inventory fields, including additional
  selectors, are unsupported.
- Select the Kubernetes namespace in the inventory with `-n` or the current context. Use `--kubeconfig` and
  `--context` to select Kubernetes access. The caller needs [get permissions](installation.md#permissions) on the
  two named resources in `config.kubebao.org/v1alpha1`. No `OpenBaoCluster` or Secret access is required.

## Verify the handoff

The example uses policy `app-read` in the root OpenBao namespace, connection `handoff` and Kubernetes namespace
`platform`. Replace the inventory file and namespace with your selection.

1. Start with read-only OpenBao permissions for the operator. After GitOps applies the policy in `Observe`,
   inspect the predicted action.

   ```sh
   kubebao config adoption compare --inventory selected/inventory.json -n platform
   ```

   Review any `Create` or `Update` before proceeding. The report lists differing field names without policy contents.

2. Check independently that the previous writer has stopped and the policy still exists. Obtain a fresh operator
   comparison after that check. Verify the policy in `Observe`.

   ```sh
   kubebao config adoption verify --inventory selected/inventory.json -n platform --mode Observe -o json
   ```

   Require exit code `0` and `comparison.effectiveDriftPolicy` equal to `Observe`. Check that
   `policy.lastSyncTime` follows writer retirement. Record `policy.uid` and `connection.uid` to check for
   replacements. The command cannot establish when the previous writer stopped.

3. Grant the operator the approved write permissions for the selected policy. Keep the policy in `Observe` while
   you verify the new access separately. Wait for fresh connection and policy syncs. Repeat the `Observe` check
   and confirm the same target before you change modes.

4. After GitOps applies the approved change to `Enforce`, wait for the operator to observe the new generation.
   Verify the policy again.

   ```sh
   kubebao config adoption verify --inventory selected/inventory.json -n platform --mode Enforce -o json
   ```

   Require `resultCode` equal to `matching` and exit code `0`. Compare the policy and connection UIDs with the
   earlier observations. Investigate replacements before continuing. Check write counts and application access
   separately.

## Interpret the report

| Exit | Result | Meaning |
| --- | --- | --- |
| 0 | `matching` | The current comparison reports `None` with no differing or unverified inputs. |
| 1 | Input error | Check flags, inventory format, namespace and kubeconfig. |
| 2 | `changes` | The operator predicts `Create` or `Update` under enforcement. |
| 3 | `blocked`, `unverified`, `unknown` | The evidence cannot verify adoption. Inspect `reason`. |

For scripts, use `-o json` and check `schemaVersion` (`v1`), `resultCode` and `exitCode`. The `comparison` field
contains the operator's report when available. It can be stale or inconsistent even when `action` is `None`.

The CLI checks inventory coverage and age before loading Kubernetes credentials. It reads the policy, reads the
connection, then confirms the policy UID and generation with a second GET. Both policy reads must agree on the
connection UID and generation, source cluster ID, OpenBao namespace, canonical ACL path, effective mode and action.
The status and the `Ready` condition must acknowledge the current generation on each read. If a reconciliation
changes the decision during collection, run the command again. Each invocation checks its own reads. It cannot
establish an atomic snapshot or track replacements across invocations.

`--request-timeout` bounds the Kubernetes reads together and defaults to 30 seconds. `--max-age` defaults to 30 minutes,
three 10-minute resync intervals. The limit applies to `exportedAt` and every `lastSyncTime`. Future times,
missing comparisons, denied reads and unsupported kinds cannot pass. A condition transition time cannot refresh a sync.

## Refresh an expired inventory

1. Configure the separate `openbao-config` exporter for the original OpenBao cluster and namespace with read access.
   Repeat the selection in a new directory outside the Git checkout. The empty OpenBao namespace selects the root.

   ```sh
   fresh=$(mktemp -d) || exit 1
   openbao-config export --inventory --policy app-read --namespace platform \
     --connection handoff --openbao-namespace "" --output-dir "$fresh/selected"
   ```

2. Compare `sourceClusterID`, `scope`, `connectionRef` and `items` with the original inventory. Stop if the target
   changed or the export is incomplete. Keep the edited Git manifests. Do not apply the regenerated manifests.

3. Pass only the fresh inventory to the check.

   ```sh
   kubebao config adoption compare --inventory "$fresh/selected/inventory.json" -n platform
   ```

   A new export does not refresh Kubernetes status. If either sync is stale, check the operator and wait for a new sync.
