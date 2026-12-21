# Compatibility

## Kubernetes

`kubebao` supports Kubernetes 1.34 and later. Pod readiness evaluation needs the kubelet to report `observedGeneration`
on Pod conditions. If a Pod condition omits it, Pod readiness coverage remains incomplete; the CLI never infers the
generation from omission.

## Shared client

The CLI pins shared client version `v0.2.1-0.20261221223005-6f69bf2cb155`, commit
`6f69bf2cb1552b08cbfb53a0523bb00ec34f31ef`, in `go.mod`. The client defines the typed evidence model,
API projections, guarded control plans, and diagnostic rules. Evidence and diagnostic policies have no
separate version numbers. The CLI keeps command JSON at `schemaVersion: "v1"` through presentation
mappings. Support bundles use one format marker.

Release builds require the exact published client in `go.mod` with `GOWORK=off` and no local replacement.
The pinned client's
[compatibility document](https://github.com/kubebao/openbao-operator-client/blob/6f69bf2cb1552b08cbfb53a0523bb00ec34f31ef/docs/compatibility.md)
describes its adapter sources and validation levels.

## API groups

Separate adapters read `kubebao.org/v1alpha1` and `openbao.org/v1alpha1`. Automatic discovery requires exactly one
group that serves `OpenBaoCluster`. `--api-group` reads only the selected group. After selection, the group and UID stay
pinned. Migration annotations do not establish identity across groups.

[Config policy checks](config.md) use only `config.kubebao.org/v1alpha1`. The client
reads the named policy before it reads the selected connection. It checks the policy binding before
that second read. Lists require `list` permission for the selected kind and namespace scope.
See [shared client development](development.md#shared-client-development) to verify the linked client.

## Validation levels

The development commands have local HTTP, shell-argument, and pseudo-terminal tests. Configuration cases
use projected producer observations and synthetic failures for Observe, Enforce, drift, post-write confirmation,
legacy schemas, denied reads, and replaced objects. Older custom resource definitions can admit a Ready
condition without the structured comparison needed by `config check` or adoption.

Lifecycle cases cover both generation acknowledgements, completed test digests, independently reported active
tests, saved requests, blocked controls, and a simulated three-voter partition sequence. The local tests do
not extend the installed operator baselines below.

### Distribution

The **Distribution rehearsal** workflow exercises Linux and macOS archives natively on amd64 and arm64. It verifies
the source commit, checksums, four binary SBOMs, Krew installation from the local archive, and a source rebuild. The
generated Homebrew formula is built and tested on macOS in a temporary prefix. This does not qualify Homebrew bottles,
Linux Homebrew installation, Apple signing, notarization, or managed-device download policies.

Packaging checks do not connect to an operator or extend the runtime baselines below.

### Operator capabilities

| Level | Coverage | Limits |
| --- | --- | --- |
| Command tests | Synthetic text and JSON output, API selection, request paths and selectors, permissions, pagination and candidate limits, UID deletion and replacement, saved-request validation, read-only control continuation, shell-quoted connection preservation, cancellation, timeouts, redirects, output failures, and sensitive-data exclusion | No API-server defaulting, admission, RBAC, or reconciliation |
| Observation and controls | Legacy operator `0.6.1` and native candidate `22894cdc0a4aa5c442a07f2bf9902fe28ce02ea1` on Kubernetes 1.36.1, Linux/arm64, OpenBao 2.7.2 | See [observation and controls](#observation-and-controls) |
| Nonempty restore observation | Native build `587dd16386bc5a234520e22eec1bbedb904fa6dd` and legacy operator `0.6.1` | See [restore observation](#restore-observation) |
| Rolling restart | Native operator `0.7.0-rc.1`, source `7b9bbf8b1a2aa3a62e2235607073df3e912643b5` | See [rolling restart](#rolling-restart) |
| Released native operator | Operator `0.7.0`, Kubernetes 1.36.1, Linux/arm64, OpenBao 2.7.2 | One Development voter with `RollingUpdate`; see [released native operator](#released-native-operator) |

API discovery, compilation, and synthetic fixtures do not qualify an operator build. Each release records the exact CLI,
client, operator image and CRD, and Kubernetes identities it was qualified against in its release notes.

Synthetic restore-test command checks cover failed, blocked, active, passed, unknown, stale, and incomplete results.
They verify warning findings, incomplete-evidence precedence, sensitive-message exclusion, and identical live/offline
findings, coverage, and captured policy. These checks do not qualify restore-test execution against an operator.

### Released native operator

On released operator `0.7.0`, the CLI listed the fixture, read its status, diagnosed its owned workload, and collected
a support bundle. Live and offline diagnosis reported the same three condition findings. Pause and resume reached
operator acknowledgement. Maintenance enable and disable reached observed propagation. The restart test checked a
server dry-run, submitted one restart, and verified convergence and replacement of the original Pod by UID.

This fixture used one voter on one Kind node, self-initialization, and enabled admission policies. Its restore list
was empty. Nonempty restore observations, read-replica pools, and Blue/Green fixtures have the separate baselines below.

### Observation and controls

The fixtures use disposable clusters with self-initialization, the Development profile, and enabled admission policies.
They cover voter-only clusters, positive and zero read pools, and an initialized revisioned blue/green pool in `Idle`.
API acceptance, operator acknowledgement, and workload annotations are separate results.

The Development fixtures report `UserAccessBootstrap=Unknown`. `doctor` reports incomplete condition coverage and exits
`3`. Bundle creation completes, and offline diagnosis reproduces the result.

### Restore observation

The native build runs in a migrated demo on Kubernetes `1.36.1+k3s1`, Linux/amd64. The legacy operator runs on
Kubernetes `1.36.1`, Linux/arm64. Both use OpenBao `2.7.2`. The legacy fixture harness verifies selected restored KV
data; the CLI reads only Kubernetes observations.

- **Native:** an unheld historical `Unknown` request and a fresh disposable target during cleanup retention. The CLI
  reports an informational finding and preserves the reported `Unknown` phase and stage. Older requests without UID
  bindings keep restore coverage insufficient.
- **Legacy:** a request that reports `Unknown` with a matching hold produces an error finding. Missing backup-counter
  evidence keeps the overall diagnosis incomplete.

Both baselines cover support-bundle collection and deterministic offline replay. A bundle can complete while diagnosis
exits `3`. To repeat the check, see the [read-only restore test](doctor.md#read-only-restore-qualification).

### Rolling restart

The fixtures run in disposable Kind clusters: one voter, three voters with one steady read replica, and one voter with a
zero-replica read pool. For each fixture, the test runs a server dry-run without persisted changes, submits one guarded
restart, waits for marker, revision, and readiness convergence, and checks that every original UID-confirmed Pod was
replaced. To repeat the check, see the [runtime test procedure](development.md#rolling-restart-runtime-qualification).

### Nix source packaging

The Nix workflow evaluates and builds the source flake natively on Linux/amd64, Linux/arm64, and macOS/arm64. It runs Go
tests and verifies source identity, CLI startup, the kubectl plugin entry point, plugin completion, and installed shell
completion. The lockfile, compiler source checksum, and Go vendor hash pin the build inputs. This does not extend
operator, Apple signing, or production qualification. Intel macOS is outside the current nixpkgs platform set; use the
archive or Homebrew installation path there.

## Unsupported

The validation above does not cover:

- operator builds outside the listed baselines;
- HA or production operation, serving health, or end-to-end application availability;
- completed upgrades, active blue/green transitions, or backup execution;
- production recovery, every restore failure mode, or the correctness of restored application data;
- rolling restart on a legacy operator or a Blue/Green topology; or
- control behavior on Kubernetes 1.34.
