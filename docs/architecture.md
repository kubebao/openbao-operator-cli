# Architecture and scope

## Overview

The CLI has two independent command groups. Both select Kubernetes credentials and a namespace from
the caller's kubeconfig. Neither requires the console, a separate service, or direct OpenBao access.

- `cluster` selects an unambiguous `OpenBaoCluster` API in `kubebao.org` or `openbao.org`. Status and checks
  read the named cluster. Doctor and support collection add bounded reads of StatefulSets, Pods, and
  restore requests. Saved requests and support bundles retain their own schemas.
- `config` uses `config.kubebao.org/v1alpha1` directly. Lists select one namespaced kind. Status reads one
  named policy or connection. With `--connection`, the CLI validates the binding before reading the named
  connection and confirming the policy UID. Only `config doctor connection/NAME --dependents` adds a
  policy LIST to a named read. Adoption validates a bounded export before loading credentials.

Status reports the operator's observations. A check evaluates one requested predicate against typed
evidence. The shared client determines which observations can improve on the same revision. The CLI
owns collection deadlines, polling, target pins, watch output, and process exit codes. A later sample
cannot inherit a successful assertion from an earlier read.

## Safety model

- **Read-only by default.** Only lifecycle controls can submit a Kubernetes change. Evidence collection never pauses
  a cluster or enables maintenance.
- **Reported state.** Values come from Kubernetes and the operator. They cannot establish current serving health.
- **Unknown stays unknown.** Evidence that could not be read, or that the operator does not report, is shown as unknown.
  It never counts as healthy.
- **Ownership by UID.** Related StatefulSets, Pods, and restores are matched through owner references and UIDs, never
  by name or label alone.
- **Guarded controls.** Each control changes one field and is bound to the cluster's UID, resource version, and
  generation, so it fails if the cluster changed since it was read. A request with an unknown outcome is never retried.
  API acceptance and operator observation are reported separately; `--wait` waits for the operator.
- **Independent controls.** Maintenance never resumes a paused cluster. A lifecycle pause does not stop config enforcement.
- **Approved fields only.** Secrets, logs, provider messages, credentials, and arbitrary annotations are not collected.
  Review resource names in a support bundle before you share it.

## Scope

The CLI inspects applied configuration. It cannot preview Git changes, confirm another writer's
retirement, or verify application permissions. Use the separate `openbao-config` exporter for adoption
and `bao` for OpenBao administration. Backup execution, upgrades, restores, scaling, installation, and
automatic repair remain outside the CLI's scope.

The implementation separates these responsibilities.

- Kubernetes discovery, resource association, and collection.
- Version-specific adapters into normalized, sanitized observations.
- Diagnostic rules that consume observations without network access.
- Bundle reading and writing.
- Guarded control requests and their verification predicates.
- Human-readable and versioned JSON rendering.

`github.com/kubebao/openbao-operator-client` owns typed evidence, approved public API projection, bounded collection,
UID associations, and pure diagnostic rules. `internal/collect` configures the caller's kubeconfig transport, declares
command scopes, and maps shared facts to CLI presentation. `internal/evidence` holds display models and the typed
normalized capture; `internal/doctor` selects policy and maps shared findings. Neither package imports Kubernetes clients.
`internal/render` owns terminal presentation: colour detection, layout, tables, trees, and plain-language wording for
shared result codes. It is the only package that imports the styling library. `internal/status`, `internal/doctor`, and
`internal/control` build text views with it. Command wrappers own JSON process envelopes, thresholds, and exit codes.
The CLI owns bounded bundle archives and offline replay. `internal/control` orchestrates shared guarded submission and
pure assessments. It owns bounded waits; collection remains read-only.

## Evidence and bundles

Preserve resource identity, collection time, producer evidence time when available, and collection outcomes. An archive
captures observations over an interval. It is not an atomic snapshot of Kubernetes.

Missing fields, forbidden access, failed collection, absent optional APIs, and unsupported interpretation remain distinct.
Current Kubernetes reads do not establish recent operator observations. Condition transition times are not reconciliation
heartbeats.

Use approved field projections before writing evidence to temporary storage or output. Exclude Secrets, raw ConfigMap
contents, literal environment values, container arguments, arbitrary annotations, and self-init payloads by default.
Bundles do not collect logs.

Live and offline diagnosis consume the same normalized observations. The selected client defines the typed model
and rules. Bundles record the CLI build, policy thresholds, and analysis reference time under one format marker.
Offline analysis retains the captured times and makes no claim about current cluster state.
Bundle readers enforce format, path, and size limits without extracting arbitrary files.

## Controls

Pause sets `spec.paused`; maintenance sets `spec.maintenance.enabled`. Pause acknowledgement does not prove that work
already started has stopped. Maintenance completion requires observed annotation propagation to the relevant workloads.
Restart sets `spec.runtime.restartAt`; observation requires the requested marker, converged revisions and replica counts,
and UID-confirmed Ready Pods under supported RollingUpdate topology. It does not establish serving health or Raft quorum.

Maintenance annotations require workload reconciliation. When both controls are needed, enable and verify maintenance
before pausing. Resume and disable maintenance are separate steps. Never resume implicitly, clear an independent recovery
hold, or change cluster state to collect diagnostics.

Controls pin the target context, API group, namespace, name, and UID. Apply field-scoped changes with optimistic
concurrency. Report API acceptance, configuration presence, and operator or workload verification separately. Waits have
bounded timeouts. A timeout after submission does not prove that the change failed and does not trigger rollback.

Compatibility is declared per operator release and capability. API discovery alone does not establish a qualified
contract. See [compatibility](compatibility.md) for validated versions and limits.

## Command results

Command wrappers own output formats, failure thresholds, and exit codes. See [output and exit codes](output.md).
