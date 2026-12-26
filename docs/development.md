# Development

## Repository layout

| Path | Contents |
| --- | --- |
| `cmd/kubebao` | Process entry point |
| `internal/cli` | Commands, output handling, and process result codes |
| `internal/buildinfo` | Version, commit, and runtime metadata |
| `internal/evidence` | Shared typed observations, references, and sanitization |
| `internal/collect` | Kubernetes access, ownership association, and approved projections |
| `internal/render` | Terminal presentation: colour detection, symbols, fields, tables, trees, and wording |
| `internal/status` | Human-readable status view |
| `internal/doctor` | Diagnostic policy, finding mapping, and the diagnosis view with its ownership tree |
| `internal/control` | Guarded control submission, bounded waits, and the control result view |
| `scripts` | Local distribution packaging and dependency license generation |
| `.github` | CI workflows and contribution templates |

## Commands

After changing a command, flag or default, run `make generate-reference` and review `docs/commands.md`.
The generator walks the standalone and plugin command trees and compares their syntax. `make check-reference`
regenerates the page in a temporary file and fails on a difference. `make check` includes this test.

| Command | Result |
| --- | --- |
| `make install` | Downloads Go module dependencies |
| `make lint` | Runs pinned golangci-lint and configured formatting checks |
| `make lint-fix` | Applies configured formatters and supported lint fixes |
| `make secret-scan` | Scans reachable local Git history with pinned Gitleaks and redacted output |
| `make check-workflows` | Validates GitHub Actions with pinned actionlint |
| `make test` | Runs Go tests with the race detector |
| `make check-terminal` | Builds the CLI and tests a pipe and 48-, 80-, and 120-column pseudo-terminals with Python 3 |
| `make check-consumer` | Verifies the standalone client dependency and tests forwarding with kubectl on `PATH` |
| `make check` | Runs lint, race tests, the terminal check, and workflow validation |
| `make build` | Builds `bin/kubebao` with version and commit metadata |
| `make vulncheck` | Checks reachable Go and standard-library vulnerabilities |
| `make licenses` | Regenerates `THIRD_PARTY_LICENSES` for linked dependencies |
| `make check-licenses` | Checks the generated dependency notices for drift |
| `make dist` | Builds four snapshot archives, SPDX SBOMs, checksums, and package metadata |
| `make release-dist` | Builds artifacts from a clean version tag without publishing |
| `make release-check` | Checks GoReleaser configuration and release safety tests |
| `make verify-dist` | Verifies artifact contents and exercises the current host's archive |
| `make verify-homebrew` | Runs the source formula's build and functional tests in a temporary prefix |

The module requires Go 1.27.5. With `GOTOOLCHAIN=auto`, the Go command selects a compatible toolchain. The Makefile pins
golangci-lint to `v2.14.0`, govulncheck to `v1.9.0`, and go-licenses to `v2.0.1`.

Formatting uses gofumpt, goimports, and golines. The line limit is 140 characters. Cognitive complexity is limited to 30.
The CLI does not inherit the console's generated-code paths or blanket security-linter exclusions.

## Build metadata and packaging

By default, Make derives the version from `git describe` and the commit from Git. Override them for a named local build:

```sh
make build VERSION=0.0.0-dev COMMIT=local
./bin/kubebao version --output json
make dist DIST_VERSION=0.0.0-dev
make verify-dist
```

GoReleaser is the distribution build implementation. `scripts/release-tool.sh` downloads GoReleaser `2.20.2` and Syft
`1.57.1` into ignored `.local/release-tools` directories. Verification also uses Krew `0.5.0`. SHA-256 pins cover each
Linux/macOS amd64/arm64 tool archive.
The first invocation requires network access, `curl`, `tar`, and `shasum`. Packaging verification requires Python 3.

The platforms are `linux/amd64`, `linux/arm64`, `darwin/amd64`, and `darwin/arm64`. Each archive contains `kubebao`,
the executable `kubectl_complete-kubebao` helper from `packaging/kubectl`, `LICENSE`, and `THIRD_PARTY_LICENSES` at its
root. The Krew manifest's caveats explain how to put the helper on `PATH`. The Homebrew formula generates shell
completions from the built binary and installs the `kubectl-kubebao` plugin symlink and the helper from the source
archive. Each SPDX SBOM describes the compiled binary and records its hash.
`dist/checksums.txt` covers all four binary archives, all four SBOMs, the source archive, and `release-info.json`.
The latter records the build kind and Apple signing mode. Package metadata is generated at
`dist/homebrew/Formula/kubebao.rb` and `dist/krew/kubebao.yaml`. The formula builds the checksummed source archive and
embeds the release version and commit. Snapshot URLs describe proposed artifacts; no corresponding
release exists. `make dist` replaces `dist/` and never publishes.

`DIST_VERSION` must be a semantic prerelease version. Distribution builds embed the actual source commit; `COMMIT`
overrides apply only to `make build`. Snapshot binaries can include uncommitted changes. GoReleaser's source archive
always contains the committed revision, so dirty snapshots can have different binary and source content. Use a clean
tagged checkout for release qualification. GoReleaser publication and Krew uploads are disabled in `.goreleaser.yaml`;
formula generation does not update the Homebrew tap.

Tagged builds are also unsigned by default. Set `KUBEBAO_NOTARIZE=true` only when a tagged build must use the Apple
credentials described in [release procedures](releases.md). Invalid values are rejected. Snapshot builds reject signing.
Here, Apple signing means Developer ID signing and notarization; it does not describe Go's platform-specific code-signing
details. No path changes quarantine attributes or disables Gatekeeper.

`make verify-dist` checks checksums, archive entries, executable permissions, SBOM binary hashes and dependencies, and
package versions and archive references. It executes the current host's archived binary with an absent kubeconfig.
It checks standalone and plugin help, version JSON, and error exit codes. It also runs the archived completion helper,
and the copy in the temporary Krew store, against the plugin, and requires the helper to match `packaging/kubectl`. It installs the generated manifest and local
archive into a temporary Krew root. If kubectl is on `PATH`, it also checks real kubectl plugin forwarding through that
installation. Cross-compilation and these offline checks do not establish operator compatibility.

The verifier also checks the source archive's Git commit, entry bounds, required inputs, formula checksum reference,
and requested signing mode. It selects the compatible Go toolchain already selected by the repository, downloads
locked dependencies, then rebuilds and exercises the source archive with module proxy access disabled during compilation.

Run `make verify-homebrew` only with a client version that the formula can fetch. Homebrew can strip
Go environment variables when it starts `brew ruby`. In a private development build, shell settings
alone cannot prevent a fetch of the unpublished revision. Skip this target unless the Ruby fixture
itself enforces a file-only `GOPROXY`, a local `GOMODCACHE`, and `GOVCS=*:off` before any Go command.
Use the [Go checks](#shared-client-development) for ordinary local verification.

`make verify-homebrew` requires installed Homebrew 7 or newer and a compatible Go toolchain. It loads the generated
formula through Homebrew, runs its dependency-fetch and build methods, and runs its functional test block with a minimal
assertion harness. The test block checks the generated bash and zsh completions, plugin help through
`kubectl-kubebao`, and plugin completion through the installed helper. It uses a
unique temporary tap directory, prefix, logs, and trust configuration; it does not register a tap or install a host
package. This checks formula behavior with the selected Go toolchain. It does not test dependency installation or bottles. Set `DIST_DIR=payload` on the verification targets to check a downloaded payload.

## Continuous integration

The Check workflow supports manual runs, pull requests, pushes to `main`, and merge groups. It runs Go checks,
vulnerability analysis,
dependency notice verification, and four-platform archive builds and verification. Generated artifacts are retained as
workflow artifacts. It also scans reachable Git history for secrets and validates workflow definitions. Ordinary checks
never publish.

The **Distribution rehearsal** workflow tests unsigned snapshot archives on all four native platforms without enabling
publication. It runs for packaging changes and supports manual runs. The tagged **Release** workflow remains disabled;
its default manual operation is also an unsigned rehearsal. Public publication requires a separate repository gate,
immutable releases, and a protected environment. Apple signing is a separate opt-in. Its runtime matrix executes the
same archived binaries and rebuilds the source on all four platforms; macOS jobs also exercise the formula.
Package promotion has a separate gate and opens PRs without merging them. See [release procedures](releases.md).

Actions are pinned to commit SHAs. Dependabot proposes weekly Go and GitHub Actions updates.

CodeQL and dependency review run automatically for public repositories. For a private repository, an administrator must
enable the applicable GitHub Code Security features and then set these repository variables to `true`:

- `ENABLE_CODE_SCANNING` for CodeQL.
- `ENABLE_DEPENDENCY_REVIEW` for dependency review on pull requests.

Until enabled, those jobs are skipped. A skipped job is not a successful security analysis. Go security linting and
`make vulncheck` remain part of the Check workflow. See [GitHub security feature availability](https://docs.github.com/en/code-security/getting-started/github-security-features).

## Shared client development

Run these commands from the CLI repository root with Go 1.27.5, Python 3, and kubectl on `PATH`.
To test resolution from scratch, set `GOMODCACHE` to an empty temporary directory first.

```sh
export GOWORK=off
go mod download -json github.com/kubebao/openbao-operator-client
make check-consumer
make check
```

`make check-consumer` builds the CLI with the workspace disabled. It checks dependency notices,
runs `go mod tidy -diff` and `go mod verify`, and rejects module replacements. It compares the
selected client version and both checksums with `go.mod` and `go.sum`. The built executable must
contain the same client version and module checksum.

The check also runs the terminal tests through `kubebao` and `kubectl kubebao`. It creates a
temporary plugin symlink and uses a loopback API. It does not install a plugin or contact a cluster.
`make check-terminal` invokes the symlink directly and does not require kubectl.

For a dependency update, select a reachable commit, run `go mod tidy` and `make licenses`, and
[update the Nix vendor hash](nix.md). Run the checks above, `make vulncheck`, `make dist`, and
`make verify-dist`. Commit the dependency files, notices, vendor hash, and compatibility record together.

### Test a private client

Use a separate copy of the CLI sources, a writable module cache, and a local file proxy. Select the reviewed
client version and its two Go checksums in the copy. Supply all other modules from a trusted local cache or
the file proxy. Disable network fallbacks for private versions. Keep the private pin out of the release
source. See the [Homebrew verification precautions](#build-metadata-and-packaging) before testing a formula.

### Test the command migration

Prefix former lifecycle commands with `cluster`, including `cluster doctor --bundle FILE` and
`cluster observe --request-file FILE`. Use `--poll-interval` for repeated reads. The earlier
`config plan` command is now `config adoption compare`. Use `config adoption verify` to check an
expected mode. For ordinary comparison, use `config check policy/NAME --connection NAME --require match`
without an inventory. Regenerate shell completions after replacing a development binary.

The command tests use loopback HTTP fixtures. They check discovery, request paths, partial lists, policy
bindings, replacement, cancellation, timeouts, and output filtering. The post-write fixtures contain
projected observations of the same applied generation before and after confirmation. The tests move sync
times into the freshness window. They make no OpenBao requests. Synthetic restart tests cover positive
partitions, stable revisions, and read-only continuation. Keep installed operator qualification separate
and record the exact image and custom resource definitions.

## Rolling-restart runtime qualification

Run `TestOperatorRestartAndRollout` only against a disposable local Kind fixture. It sends a server dry-run request,
submits one guarded restart, waits for observed convergence, and checks that every original UID-confirmed Pod was
replaced. The test creates no Kubernetes resources. It requires an existing healthy fixture with the native API,
RollingUpdate strategy, and get/patch permission on the selected cluster plus namespace StatefulSet and Pod lists.

Set all fixture identifiers and the mutation opt-in before running it:

```sh
KUBEBAO_TEST_RESTART_ALLOW_MUTATION=true \
KUBEBAO_TEST_RESTART_KUBECONFIG=/path/to/disposable-kubeconfig \
KUBEBAO_TEST_RESTART_CONTEXT=kind-restart-fixture \
KUBEBAO_TEST_RESTART_NAMESPACE=restart-tests \
KUBEBAO_TEST_RESTART_CLUSTER=bao \
KUBEBAO_TEST_RESTART_TARGET_UID='<exact-cluster-uid>' \
GOWORK=off go test -race -count=1 ./internal/cli -run '^TestOperatorRestartAndRollout$' -v
```

The harness rejects non-Kind context names, missing fixture identifiers, or a mismatched target UID before submission.
Its mutation opt-in is separate from ordinary `make check`. Use a separate fixture for each intended topology and
record the operator source, image, CRD, Kubernetes, client, and CLI identities with the results. The UID replacement
check belongs to this harness; command assessment reports current rollout convergence without attributing causality.

## Read-only restore qualification

`TestOperatorRestoreDoctorAndBundleReplay` observes a caller-provisioned restore through live diagnosis, support-bundle
collection, and repeated offline diagnosis. It creates no Kubernetes resources. Run it after the fixture reaches a stable
reported phase. Ordinary `make check` skips this test; a skipped test adds no operator qualification.

Set these environment variables with the prefix `KUBEBAO_TEST_RESTORE_`:

| Suffix | Required value |
| --- | --- |
| `KUBECONFIG` | Dedicated kubeconfig path |
| `CONTEXT` | Context in that kubeconfig |
| `API_GROUP` | `kubebao.org` or `openbao.org` |
| `NAMESPACE` | Namespace containing the cluster and restore request |
| `CLUSTER`, `TARGET_UID` | Cluster name and expected current UID |
| `REQUEST`, `REQUEST_UID` | Restore request name and UID |
| `PHASE` | Expected reported restore phase |
| `CANDIDATE_COUNT` | Exact count of all restore requests in the namespace, from 1 to 1,000 |
| `COVERAGE` | Expected restore-rule state: `evaluated` or `insufficient_evidence` |
| `MISSING_REASON` | Required when coverage is insufficient; for example, `association_unconfirmed` |
| `FINDING_SEVERITY` | Expected finding for that request: `none`, `info`, or `error` |
| `EXIT_CODE` | Expected diagnosis exit code with `--fail-on none`: `0` or `3` |

Run the test with workspace resolution disabled:

```sh
GOWORK=off go test -count=1 -timeout=3m -v ./internal/cli \
  -run '^TestOperatorRestoreDoctorAndBundleReplay$'
```

The test verifies the declared target UID, request UID, phase, UID association, and final target verification. It retains
every admitted restore candidate, including requests without confirmed associations. Older unconfirmed requests can
therefore keep coverage insufficient. The test checks the declared coverage and exit code without changing the CLI's
historical-restore policy. Offline diagnosis uses the bundle's captured policy and reference time.
