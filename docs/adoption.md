# Verify an existing policy with an export inventory

Use this procedure for an unchanged transfer of `app-read`. For ordinary checks without an inventory,
see [inspect applied configuration](config.md). The CLI only reads the inventory and Kubernetes resources.

## Adoption requirements

Use `kubebao config adoption compare` to inspect the operator's reported comparison.
Use `kubebao config adoption verify` to require a matching comparison in a selected effective mode.
Both commands assess the applied specification. They cannot preview unapplied Git changes, reserve remote
state, or prove that a write occurred.

- Select one `OpenBaoPolicy` with `deletionPolicy: Retain` and a namespaced `OpenBaoConnection`. The operator and
  custom resource definitions must support `status.comparison` on the policy and `status.lastSyncTime` on both
  resources. Declare the mode on the policy. Verify that the installed schema preserves the enforcement decision.
- Supply a regular JSON file of at most 64 KiB from a selected `openbao-config export --inventory --policy` run.
  Point `--inventory` directly at the file. The CLI rejects symbolic links.
  The supported schema is `config.kubebao.org/export/v1alpha1`. The file must contain one complete mapping without
  skips, omissions or failed reads. Use the export as written. Extra inventory fields, including additional
  selectors, are unsupported.
- Select the Kubernetes namespace in the inventory with `-n` or the current context. Use `--kubeconfig` and
  `--context` to select Kubernetes access. The caller needs [get permissions](installation.md#permissions) on the
  two named resources in `config.kubebao.org/v1alpha1`. No `OpenBaoCluster` or Secret access is required.

## Select the inventory

The export owner runs the separate `openbao-config` tool with read access to the intended OpenBao cluster
and namespace. Use a new directory outside the delivery repository. For the following example, confirm
the root OpenBao namespace and the cluster ID independently before export.

```sh
umask 077
openbao-config export --inventory --policy app-read --namespace platform-config \
  --connection default --openbao-namespace "" --output-dir app-read-export
```

Stop on any export error. Check the export for omissions and confirm the policy, cluster ID, namespaces
and connection. If the owner already provided a verified inventory, use its actual path in the commands
below. The example uses `app-read-export/inventory.json`.
Keep this inventory separate from other exports. A provisioning check for `payments-read` needs no inventory.
Do not edit an inventory to change the binding. Re-export the selection if any field differs.
For export and delivery prerequisites, see the Configuration operator manual in `docs/guide/README.md`
in the matching operator checkout.

## Verify the handoff

The example uses policy `app-read` in the root OpenBao namespace, connection `default` and Kubernetes namespace
`platform-config`. Replace the inventory file and namespace with your selection.

1. For an unchanged adoption, keep operator access read-only. Apply `Observe`, `Retain` and
   `initialSyncPolicy: RequireMatch` through Git. Check the delivered generation and target.

   ```sh
   kubebao config adoption compare --inventory app-read-export/inventory.json -n platform-config
   ```

2. Stop the previous writer, withdraw its write access and drain outstanding requests.
   Confirm that the qualifying observation **started** after this boundary, allowing for clock uncertainty.
   A later sync completion alone cannot prove this. Obtain a fresh review if needed.

   ```sh
   kubebao config adoption verify --inventory app-read-export/inventory.json -n platform-config --mode Observe -o json
   ```

   Require exit 0. Check the selected policy and connection UIDs, remote target and comparison.
   Confirm the reviewed revision independently before proceeding.
   The controller's 30-minute review window starts at the reported review start. Increasing `--max-age`
   cannot extend that window.

3. Review the operator's permissions for later corrections. After approval, change only `driftPolicy`
   to `Enforce`. Confirm that GitOps delivered the new generation, then run the check.

   ```sh
   kubebao config adoption verify --inventory app-read-export/inventory.json -n platform-config --mode Enforce -o json
   ```

   Require `matching`, `established: true` and exit 0. Confirm the same binding and verified establishment.
   Audit policy writes and test workload access independently. A later drift correction is a separate operation.

## Interpret the report

| Exit | Result | Meaning |
| --- | --- | --- |
| 0 | `matching` | The current comparison reports `None` with no differing or unverified inputs. |
| 1 | Input error | Check flags, inventory format, namespace and kubeconfig. |
| 2 | `changes` | The comparison reports a difference. It does not predict a write. |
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
   openbao-config export --inventory --policy app-read --namespace platform-config \
     --connection default --openbao-namespace "" --output-dir "$fresh/app-read-export"
   ```

2. Compare `sourceClusterID`, `scope`, `connectionRef` and `items` with the original inventory. Stop if the target
   changed or the export is incomplete. Keep the edited Git manifests. Do not apply the regenerated manifests.

3. Pass only the fresh inventory to the check.

   ```sh
   kubebao config adoption compare --inventory "$fresh/app-read-export/inventory.json" -n platform-config
   ```

   A new export does not refresh Kubernetes status. If either sync is stale, check the operator and wait for a new sync.
