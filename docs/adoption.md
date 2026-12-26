# Verify an existing policy with an export inventory

Follow **Hand off one existing ACL policy** in the matching Configuration operator guide
(`docs/guide/adoption.md`). Use these optional checks at the corresponding stages for `app-read`.
For ordinary checks without an inventory, see [inspect applied configuration](config.md).

The CLI reads the inventory and Kubernetes resources. Keep the guide's independent checks of trust,
applied revision, stored spec, writer retirement, audit activity and workload access. Stop if evidence is missing.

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

Have the export owner follow the configuration guide's single-policy export and selection check. Use a separate
OpenBao read token in a private session. Confirm the token source, server, trust, cluster ID and root namespace
before export. The Kubernetes reader can use the verified inventory without that token.

Keep the original inventory outside delivery. Stop on any export error, omission or changed selection. Repeat the
export in a new directory if needed. Never edit the inventory to change the binding.

## Verify the handoff

Set `CTX` to the approved Kubernetes context and `INVENTORY` to the absolute path of the verified inventory.
Keep `platform-config/app-read`, namespaced connection `platform-config/default` and the root OpenBao path
`sys/policies/acl/app-read`. At each delivery, check the exact applied revision and stored spec with the owners.
Run the guide's named reads. Check both UIDs, generations, binding, mode and decision. Stop on a failed check,
a missing report or any unexpected result. Keep the previous writer active through step 2.

1. Deliver `Observe` with `Retain` and no initial choice. Keep the operator read-only. Compare the applied policy.

   ```sh
   kubebao config adoption compare --inventory "${INVENTORY:?}" -n platform-config --context "${CTX:?}" -o json
   ```

   Require exit 0 and JSON `resultCode: matching`. Independently verify zero operator write attempts.
   You can stop here without transferring control.

2. Obtain approval to stage an unchanged transfer. Add only `initialSyncPolicy: RequireMatch` in a separate
   `Observe` revision. Repeat the comparison. Require exit 0 and `matching` before retiring the writer.
   Check `Observed/Compared`, `RequireMatch`, `reviewAction: None` and the reviewed version in the named reads.
   Confirm that version and any modification time with the service owner. A matching result alone cannot
   establish which choice you intended.

3. Have the previous owner and issuer withdraw write access and drain requests without deleting the policy.
   Require independent evidence of withdrawal and completed requests. Keep both writers disabled. Wait for a
   fresh review of the same revision. Require equal read and review starts strictly after retirement, allowing
   for clock uncertainty. Verify the observation.

   ```sh
   kubebao config adoption verify --inventory "${INVENTORY:?}" -n platform-config \
     --context "${CTX:?}" --mode Observe -o json
   ```

   Require exit 0 and `matching`. Use the named reads for version and `modifiedAt`. The controller's 30-minute
   review window starts at the qualifying review start. Increasing `--max-age` cannot extend it.

4. Obtain activation approval. Confirm the operator has only read and patch access on this policy. Recheck
   the binding and review. Change only `driftPolicy` to `Enforce` in the next generation. Verify delivery and
   the named reads again, then check establishment.

   ```sh
   kubebao config adoption verify --inventory "${INVENTORY:?}" -n platform-config \
     --context "${CTX:?}" --mode Enforce -o json
   ```

   Require exit 0, `matching` and `established: true` on the same binding and revision. Have the audit reviewer
   confirm zero attempted and committed policy mutations during activation. Check fresh and existing sessions.

After retirement, keep competing writers disabled on uncertainty. Follow the configuration guide's recovery or
handback procedure. Withdraw and drain operator writes before a receiving writer resumes. A receipt alone cannot
prove the current state. Its absence cannot rule out a write.

## Interpret the report

These result codes appear in JSON. The default text headline for a match is “Policy matches at last reported sync”.
Preserve the exit code in either format.

| Exit | Result | Meaning |
| --- | --- | --- |
| 0 | `matching` | The current comparison reports `None` with no differing or unverified inputs. |
| 1 | Command error or `not_found` | Check inputs, configuration and output. A missing initial policy returns `policy_not_found`. |
| 2 | `changes` | The comparison reports a difference. It does not predict a write. |
| 3 | `blocked`, `unverified`, `unknown` | The evidence cannot verify adoption. Inspect `reason`. |

A missing referenced connection or deletion before the confirming read leaves the check incomplete (exit 3).
A missing Kubernetes policy cannot prove remote absence. Return to the delivery owner. Skip list suggestions
if you have only named read access.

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

1. Have the export owner repeat the selection in a separate session for the original OpenBao cluster.
   Use a new directory outside the Git checkout. The empty OpenBao namespace selects the root.

   ```sh
   fresh=$(mktemp -d) || exit 1
   openbao-config export --inventory --policy app-read --namespace platform-config \
     --connection default --openbao-namespace "" --output-dir "$fresh/app-read-export"
   ```

2. Require successful export. Compare `sourceClusterID`, `scope`, `connectionRef` and `items` with the original
   inventory. Stop if the target changed or the export is incomplete. Keep the reviewed manifests unchanged.

3. In the Kubernetes reader session, set `INVENTORY` to the verified fresh inventory path. Compare again.

   ```sh
   kubebao config adoption compare --inventory "${INVENTORY:?}" -n platform-config --context "${CTX:?}" -o json
   ```

   Require exit 0 and `matching` for unchanged adoption. A new export cannot refresh Kubernetes status.
   If either sync is stale, check the operator and wait for a new sync.
