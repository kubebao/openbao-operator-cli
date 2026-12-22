<div align="center">

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/images/kubebao-logo-dark.webp">
  <img src="docs/images/kubebao-logo.webp" alt="KubeBao" width="160">
</picture>

# OpenBao Operator CLI

**Inspect OpenBao clusters, connections, and policies through Kubernetes.**

[Quick start](#quick-start) • [Install](docs/installation.md) • [CLI manual](docs/README.md) • [Contributing](CONTRIBUTING.md)

</div>

> [!NOTE]
> [Build from source](docs/installation.md#build-from-source) with access to the exact pinned client.
> Release archives, Homebrew, and Krew are not available yet.

`kubebao cluster` works with the [OpenBao Operator](https://github.com/kubebao/openbao-operator).
`kubebao config` works with the OpenBao Config Operator. Each group works independently. Use either
`kubebao` or `kubectl kubebao` with the same arguments.

The CLI uses your kubeconfig. It does not read Kubernetes Secrets or connect to OpenBao. Only the
[cluster controls](docs/controls.md) can submit changes. Manage policies and connections through Git.
See the [safety model](docs/architecture.md#safety-model).

[KubeBao](https://kubebao.org) maintains this independent open-source project. It is not an official OpenBao project.

## Quick start

Run `kubebao --help` without credentials to explore both groups. For live commands, select the Kubernetes
context with `--context` and the kubeconfig file with `--kubeconfig`. Check the context and namespace at the
top of each report. Replace the example names with your own.

### Inspect a cluster

```sh
kubebao cluster list -n security
kubebao cluster status prod -n security
kubebao cluster doctor prod -n security
kubebao cluster check prod -n security --require available
kubebao cluster check prod -n security --require latest-backup-tested
```

Status reads the cluster. Doctor adds related workloads and restore requests. The availability check
requires a current `Available=True` condition. The backup check requires a passing completed restore test
for the latest reported snapshot. [Read what each check establishes](docs/status.md#check-a-requirement).

### Inspect an applied policy

```sh
kubebao config list connections -n platform-config
kubebao config list policies -n platform-config
kubebao config status policy/payments-read -n platform-config --connection default
kubebao config doctor connection/default -n platform-config
kubebao config check policy/payments-read -n platform-config --connection default --require match
```

These commands need no export or lifecycle operator. A match verifies the operator's comparison for
the applied generation. In `Enforce`, the check also requires verified establishment. Confirm Git delivery
and application access separately. If you have only policy
read access, omit `--connection` from status. [Inspect or adopt a policy](docs/config.md).

### Automate a check

Add `-o json` for a versioned report. Use `--wait --wait-timeout 2m` to wait for the same revision.
A check exits 0 when satisfied, 2 when unmet, or 3 when blocked or incomplete. Invalid requests and
target selection errors exit 1. A successful status read can still show a fault. See
[output and exit codes](docs/output.md).

## Requirements

| Component | Requirement |
| --- | --- |
| Lifecycle | An `OpenBaoCluster` served by `kubebao.org/v1alpha1` or `openbao.org/v1alpha1` |
| Configuration | Namespaced `OpenBaoPolicy` or `OpenBaoConnection` resources in `config.kubebao.org/v1alpha1` |
| Kubernetes | CLI baseline 1.34. Guarded configuration requires 1.35 or later. See [compatibility](docs/compatibility.md). |
| Access | A kubeconfig with [permissions for the selected commands](docs/installation.md#permissions) |

## Commands

| Command | Purpose | Changes Kubernetes |
| --- | --- | --- |
| [`cluster list`, `cluster status`](docs/status.md) | Find a cluster or watch its reported state | No |
| [`cluster check`](docs/status.md#check-a-requirement) | Check availability or the latest backup test | No |
| [`cluster doctor`](docs/doctor.md) | Diagnose a live cluster or replay a bundle offline | No |
| [`cluster support-bundle`](docs/support-bundles.md) | Save projected evidence and findings to a local archive | No |
| [`cluster pause`, `cluster resume`](docs/controls.md) | Change lifecycle reconciliation | Yes |
| [`cluster maintenance enable`, `cluster maintenance disable`](docs/controls.md) | Set maintenance mode | Yes |
| [`cluster restart`](docs/controls.md#rolling-restart) | Request an operator-managed rolling restart | Yes |
| [`cluster observe`](docs/controls.md#continue-observation) | Verify a saved request without resubmitting it | No |
| [`config list`, `config status`](docs/config.md) | Find policies or connections and watch a named resource | No |
| [`config doctor`](docs/config.md#diagnose-a-connection) | Diagnose a policy or connection and optional dependents | No |
| [`config check`](docs/config.md#check-the-applied-policy) | Check one policy against a selected connection | No |
| [`config adoption compare`, `config adoption verify`](docs/adoption.md#verify-the-handoff) | Assess a selected export or verify a handoff | No |
| [`completion`](docs/installation.md#shell-completion), `version` | Generate a shell script or print build information | No |

Use `--help` after a command for flags and examples. The CLI does not start backups, upgrades, restores,
installation, scaling, or automatic repairs. Use `bao` for OpenBao administration.

## Documentation

- [First steps](docs/README.md) · [Command reference](docs/commands.md) · [Policy adoption](docs/adoption.md)

- [Installation](docs/installation.md) · [Cluster status and checks](docs/status.md) · [Configuration](docs/config.md)
- [Cluster diagnosis](docs/doctor.md) · [Support bundles](docs/support-bundles.md) · [Controls](docs/controls.md)
- [Output and exit codes](docs/output.md) · [Architecture](docs/architecture.md) · [Compatibility](docs/compatibility.md)
- [Development](docs/development.md) · [Releases](docs/releases.md)

## Contributing

Contributions are welcome. Read [CONTRIBUTING.md](CONTRIBUTING.md) for the workflow and conventions, and
[development](docs/development.md) for checks and packaging. Report security issues privately as described in
[SECURITY.md](SECURITY.md).

## License

Licensed under the [Apache License 2.0](LICENSE). Third-party notices are in
[THIRD_PARTY_LICENSES](THIRD_PARTY_LICENSES).

The KubeBao name and logo identify the KubeBao project. The Apache License 2.0 does not grant permission to use them, as
stated in section 6 of the license.
