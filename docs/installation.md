# Installation

Build the CLI from a checkout with Go, or [use Nix](nix.md). The CLI is unreleased. The download,
Homebrew, and Krew instructions below apply after publication.

## Build from source

Run these commands from the repository root with Go 1.27.5 and Make. The build downloads the shared
client pinned in `go.mod`. Setting `GOWORK=off` prevents a parent workspace from selecting a different client.

```sh
GOWORK=off make build
go version -m ./bin/kubebao
./bin/kubebao version --output json
./bin/kubebao cluster --help
./bin/kubebao config --help
```

Check the entry for `github.com/kubebao/openbao-operator-client` in the build information. Its version
must match `go.mod` and its checksum must match `go.sum`. Both help commands work without a cluster.

The standalone CLI does not require kubectl, the console, or a backend service. To use the same binary as
a kubectl plugin, install it on `PATH` as `kubectl-kubebao`. Run `kubectl kubebao cluster --help` or
`kubectl kubebao config --help`. Pass connection flags after `kubectl kubebao`.

## Download a release

Release archives target Linux and macOS on amd64 and arm64. Select the archive that matches the host. Published
releases include `checksums.txt`, one SPDX SBOM per binary, and a build-provenance bundle. The CLI has its own version;
the release notes identify tested operator versions and capabilities.

Apple Developer ID signing and notarization are optional. Check `appleSigning` in the checksummed `release-info.json`:
`none` means the binaries have no Developer ID signing or notarization from this release process;
`developer-id-notarized` means that the release requested and verified both. The release also includes a checksummed
source archive for source builds. Build provenance and Apple notarization are separate checks.

After the selected release is published, download its files with the GitHub CLI. This example selects Linux/amd64:

```sh
version=0.1.0
platform=linux_amd64
gh release download "v${version}" --repo kubebao/openbao-operator-cli --dir "kubebao-${version}"
cd "kubebao-${version}"
shasum -a 256 -c checksums.txt
gh attestation verify "kubebao_${version}_${platform}.tar.gz" \
  --repo kubebao/openbao-operator-cli \
  --signer-workflow kubebao/openbao-operator-cli/.github/workflows/release.yml \
  --bundle provenance.sigstore.json
```

The checksum check must pass for every listed file. The attestation check must report a verified statement from the
named release workflow. Checksums detect changed files; the attestation binds them to the workflow identity.

After both checks pass, extract and install the binary:

```sh
tar -xzf "kubebao_${version}_${platform}.tar.gz" kubebao LICENSE THIRD_PARTY_LICENSES
mkdir -p "$HOME/.local/bin"
install -m 0755 kubebao "$HOME/.local/bin/kubebao"
```

Add `$HOME/.local/bin` to `PATH` if necessary. Keep the license notices with any redistributed archive.

On macOS, Gatekeeper can block a downloaded binary without Developer ID signing or notarization. If this happens,
use the source-building Homebrew formula or build from source. The installers do not remove quarantine attributes
or disable Gatekeeper. Startup tests on extracted archives do not qualify every browser-download or managed-device
policy path.

For an internal mirror, retain the original archives, checksums, SBOMs, and provenance bundle. Offline attestation
verification also needs trusted verification material. Follow GitHub's
[offline verification procedure](https://docs.github.com/en/actions/how-tos/secure-your-work/use-artifact-attestations/verify-attestations-offline).

## Homebrew

After the official tap contains the stable release:

```sh
brew install --formula kubebao/tap/kubebao
kubebao version
```

Upgrade through the same tap:

```sh
brew upgrade --formula kubebao/tap/kubebao
```

The formula installs `kubebao`, the kubectl plugin `kubectl-kubebao` (a symlink to the same binary), and the
`kubectl_complete-kubebao` completion helper, so `kubectl kubebao` works without Krew:

```sh
kubectl kubebao version
kubectl kubebao cluster status prod -n security --context production
```

Install the plugin through Homebrew or Krew, not both. kubectl uses the first `kubectl-kubebao` on `PATH`, and
`kubectl plugin list` warns about the shadowed copy.

The formula builds from the release's checksummed source archive on macOS or Linux. It installs Go as a build
dependency and uses the module's locked dependencies. Use Homebrew 7 or newer and a Go formula that satisfies the
version required by `go.mod`. The installed CLI does not need Go or an Apple Developer account. Building takes longer
than installing a precompiled archive. Use a direct versioned download when an automation job requires an exact version.

## Krew

After the plugin is accepted into the default Krew index:

```sh
kubectl krew install kubebao
kubectl kubebao version
kubectl kubebao cluster status prod -n security --context production
```

Upgrade with `kubectl krew upgrade kubebao`. Krew uses the same executable as the standalone CLI and exposes it as
`kubectl kubebao`. Use downloads or Homebrew when the standalone `kubebao` command is required; Homebrew also installs
the plugin, so do not install both. Put kubeconfig and
context flags after `kubectl kubebao` so that kubectl forwards them to the plugin.

## Shell completion

`kubebao completion bash|zsh|fish|powershell` prints a completion script. Load it in the shell profile:

```sh
source <(kubebao completion bash)                                   # ~/.bashrc
kubebao completion zsh > "${fpath[1]}/_kubebao"                     # once, then restart zsh
kubebao completion fish > ~/.config/fish/completions/kubebao.fish   # once
```

Completion suggests commands, flags, fixed values, and local kubeconfig contexts. Completing a cluster
name requests a bounded LIST of `openbaoclusters`. Config completion suggests `policy/` and `connection/`
locally, then lists the selected kind when you complete its name. Completing `--connection` lists only
namespaced connections. The default completion timeout is five seconds. A failed LIST does not prevent
you from typing a name or using a named GET.

Homebrew installs bash, zsh, fish, and PowerShell completions for `kubebao` automatically. It also installs
`kubectl_complete-kubebao`, so `kubectl kubebao` completes without further setup.

For the kubectl plugin, kubectl 1.26 and newer completes plugin arguments through an executable named
`kubectl_complete-kubebao` on `PATH`. Every release archive contains this helper next to `kubebao`. It runs
`kubectl-kubebao __complete` from `PATH`, so one copy keeps working across upgrades.

- Krew extracts the helper but links only the plugin. Copy it once, as the post-install message shows:

  ```sh
  cp "${KREW_ROOT:-$HOME/.krew}/store/kubebao/v<version>/kubectl_complete-kubebao" "${KREW_ROOT:-$HOME/.krew}/bin/"
  ```

- For a direct download, install `kubectl_complete-kubebao` in the same `PATH` directory as `kubectl-kubebao`.

## Permissions

The CLI uses your Kubernetes credentials. Select the context and namespace before you run a command. Grant
access to named resources where possible. A LIST needs permission across the requested namespace or, with
`-A`, across all namespaces. A named command does not need completion or inventory access.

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

## Verify an installation

Run `kubebao version --output json`, or `kubectl kubebao version --output json` for Krew. The result contains the CLI
version, source commit, Go version, operating system, and architecture. Use one installation method for each executable
on `PATH` so upgrades select the intended version.

Windows packages, OS package repositories, container images, and self-update commands are outside the distribution
scope. See [compatibility](compatibility.md) for validated versions and limits. Installing a binary does not extend
that validation.
