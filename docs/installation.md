# Build and verify the CLI

Use a source checkout with its pinned dependencies. You need Go 1.27.5, Make and a trusted source for the
modules in `go.mod`. If a pinned revision is unpublished, obtain it through the project owner’s approved
module mirror or a populated module cache. Stop if you cannot resolve the exact revision. This procedure
does not require a published CLI release, a Kubernetes cluster or OpenBao credentials.

## Build from source

1. From the repository root, build without a parent Go workspace.

   ```sh
   GOWORK=off make build
   go version -m ./bin/kubebao
   ./bin/kubebao version -o json
   ```

   Check the source commit, system and architecture in the version report. In the build information, check
   that `github.com/kubebao/openbao-operator-client` matches the version in `go.mod` and the checksum in
   `go.sum`. Reject unexpected replacements. Check the [operator baselines](compatibility.md) separately.

2. Add the build directory to this shell’s search path. Confirm that the shell selects this binary.

   ```sh
   export PATH="$PWD/bin:$PATH"
   command -v kubebao
   kubebao cluster --help
   kubebao config --help
   ```

   Both groups must appear in help. For live commands, use only a trusted binary and kubeconfig.
   The standalone command runs without kubectl.

## Use the same binary as a kubectl plugin

If you use kubectl, create the plugin link from the same checkout. Check for an existing plugin first.
If another installation already provides the command, resolve the conflict before continuing.

```sh
ln -s kubebao bin/kubectl-kubebao
kubectl plugin list
kubectl kubebao version -o json
kubectl kubebao config check --help
```

Verify that kubectl selects the link in your build directory. The plugin and standalone version reports
must agree. Supply `--context`, `--namespace` and `--kubeconfig` after the plugin command.

## Shell completion

Choose the command for your shell. For example, load Bash completion in the current shell.

```bash
source <(kubebao completion bash)
```

See [completion commands](commands.md#kubebao-completion) for Zsh, Fish and PowerShell. To enable argument
completion in a kubectl installation with plugin completion support, place the executable helper from
`packaging/kubectl/kubectl_complete-kubebao` beside `kubectl-kubebao` on your search path.

Completion suggests commands, flags, fixed values, and local kubeconfig contexts. Completing a cluster
name requests a bounded LIST of `openbaoclusters`. Config completion suggests singular and plural prefixes
locally, such as `policy/` and `policies/`. It lists only the selected kind when you complete a name. Completing `--connection` lists only
namespaced connections. The default completion timeout is five seconds. A failed LIST does not prevent
you from typing a name or using a named GET.

## Permissions

The CLI uses your Kubernetes credentials. Select the context and namespace before you run a command. Grant
access to named resources where possible. A LIST needs permission across the requested namespace or, with
`-A`, across all namespaces. Reading a named resource does not require permission to list that resource kind.

| Command | Kubernetes access |
| --- | --- |
| `cluster status`, `cluster check` | `get` on the named `openbaoclusters` resource |
| `cluster list` | `list` on `openbaoclusters` |
| `cluster doctor`, `cluster support-bundle` | Named cluster `get` and namespace `list` on `statefulsets`, `pods`, and `openbaorestores` |
| `cluster pause`, `cluster resume`, `cluster maintenance`, `cluster restart` | Named cluster `get` and `patch`. Maintenance and restart waits also list `statefulsets` and `pods` |
| `cluster observe` | Named cluster `get` and the same workload reads as the saved operation |
| `config list policies`, `config list connections` | `list` on the selected kind, `openbaopolicies` or `openbaoconnections` |
| `config status`, `config doctor` | `get` on the named policy or connection. With `--connection`, read both named objects |
| `config doctor connection/NAME --dependents` | Named connection `get` and namespace `list` on `openbaopolicies` |
| `config check`, `config adoption compare`, `config adoption verify` | `get` on the named policy and its selected connection in the same namespace |

Lifecycle commands use discovery for `kubebao.org` or `openbao.org`. If both APIs serve `OpenBaoCluster`, choose
one with `--api-group`. Saved requests already specify the API group. Config commands read `config.kubebao.org`
directly. Help, version, completion script generation, and offline bundle diagnosis need no cluster access.
No command needs Secret access, Pod logs, `exec`, or port forwarding.

The control permissions in the table cover API authorization. Admission can reject existing fields even when
the caller can patch the selected resource. A custom plugin command can require delegated `usecustomexecutables`
on the named `openbaoclusters.kubebao.org` resource. Leave special permissions out of default roles. Ask the
platform owner to [review the admission requirements](controls.md#submission).

Return to [first steps](README.md#verify-the-cli-and-select-a-target) to select a resource.
