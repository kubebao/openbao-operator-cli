# Collect and diagnose a support bundle

`support-bundle` writes approved Kubernetes observations and a diagnostic report to a local archive. It uses the same
read-only collector and permissions as [doctor](doctor.md). It does not pause the cluster, enable maintenance, upload
data, read Secrets, or contact OpenBao or cloud APIs.

Confirm the selected context, namespace and cluster first. Choose a new file in a restricted directory.

```sh
kubebao cluster support-bundle prod -n security --output-file prod-support.tar.gz -o json
```

Review the [collection result](#results) and the captured identity before sharing the file. To diagnose
the same evidence without access to the cluster, use [offline diagnosis](#offline-diagnosis). Preserve the
original archive and record how you obtained it. A format check alone cannot authenticate its source.

The output directory must exist. The command refuses to replace an existing output file unless `--overwrite` is set.
It finalizes a mode `0600` temporary archive in that directory, then publishes it atomically. The temporary file is
removed after success or failure. No unprojected evidence enters temporary files.

Collection has the same candidate, page, byte, and duration bounds as `doctor`. An interrupt stops collection. The CLI
then allows up to ten seconds to finalize already captured evidence. A forced process termination can prevent cleanup
or publication.

Live `doctor` and offline `doctor --bundle` report the same `restoreTest` summary from captured backup status. The comparison
uses the latest backup and the last completed restore test as of collection. It has no effect on findings or exit codes.

## Contents and disclosure scope

Format `v3` contains four regular files:

```text
manifest.json
summary.txt
findings.json
evidence/capture.json
```

The manifest has one format marker: `formatVersion: "v3"`. The reader rejects other formats. Collect a new bundle
with the current CLI when a bundle uses an unsupported format, including earlier `v1` and `v2` bundles. No migration
reader is provided.

- `manifest.json` records the bundle format, CLI build, selected target, collection interval,
  collection result and steps, requested timeout, log option, and diagnostic policy. The policy contains the selected
  rule IDs, thresholds, and analysis reference time. The client release defines evidence and rule semantics.
- `summary.txt` contains captured times, collection results, findings, references, and coverage limits as plain text
  without terminal escape sequences. It uses the verbose doctor layout.
- `findings.json` contains the mapped findings, coverage, policy, and diagnostic completeness.
- `evidence/capture.json` contains the shared normalized observations. It is `null` when discovery or the initial
  cluster read prevents evidence capture. Named collection failures remain in the manifest.

The current collector covers the target cluster and bounded StatefulSet, Pod, and snapshot-restore candidates. It
retains admitted candidates, including foreign and unconfirmed candidates, so collection counts and offline association
checks remain reproducible. StatefulSet and Pod reads use the cluster selector; restore candidates come from a bounded
namespace LIST. Labels select candidates and do not prove ownership. The bundle can therefore include names, UIDs, and
approved operational fields for candidates that do not belong to the selected cluster. It contains no raw namespace dump.

Projection excludes raw ConfigMap contents, container arguments, literal environment values, arbitrary annotations,
authentication references, self-init payloads, and provider messages. Logs are not implemented, and no `logs/` directory
is present. Jobs, PVCs, Services, Events, tenant resources, and operator Deployments are not collected by this version.

Review a bundle before sharing it. Resource names, approved metadata, and operational observations can contain sensitive
information. Projection and known-pattern redaction do not guarantee that every sensitive value is removed.

## Results

Collection completeness and diagnostic completeness are separate:

- `0`: collection completes and the archive is published. Findings or incomplete rule coverage do not change this code.
- `1`: invalid input, configuration failure, invalid normalized evidence, archive failure, or output failure.
- `3`: collection is partial and a usable archive is published. Text output includes its path.

The [JSON report](output.md) includes `formatVersion`, `collectionResult`, and `diagnosticComplete`.
Its `resultCode` is `completed` or `partial`. JSON omits the local archive path. Keep the value of
`--output-file` if a script needs the path later. A report failure can return `1` after the archive
is written. The archive remains available.

The bundle captures observations over an interval. It is not an atomic Kubernetes snapshot. Collection time, producer
observation time, and condition transition time retain their separate meanings. Failed or skipped reads do not prove
health. Skipped reads retain an unknown collection time.

## Offline diagnosis

```sh
kubebao cluster doctor --bundle prod-support.tar.gz
kubebao cluster doctor --bundle prod-support.tar.gz --verbose
kubebao cluster doctor --bundle prod-support.tar.gz --output json --fail-on error
```

Offline diagnosis loads no kubeconfig and makes no network requests. It uses the captured evidence, policy, and analysis
reference time. It recomputes findings and coverage; it does not trust `summary.txt` or `findings.json` as evidence.
With the same CLI build, equivalent live and offline inputs produce the same findings and coverage.

The report describes the captured cluster state. It does not establish the current state. Text identifies offline
analysis and captured times. JSON uses `source: "bundle"`. Kubernetes flags, a cluster name, and `--max-backup-age` cannot
be combined with `--bundle`. Output and failure-threshold options remain available. Doctor retains its usual exit codes,
including `2` for findings and `3` for incomplete collection or evaluation.

The reader accepts only bundle format `v3` and the current typed evidence shape. It rejects unknown JSON fields and
invalid evidence. It preserves the captured policy and reference time. Use the recorded CLI build to reproduce its
diagnostic semantics; rule behavior changes with the pinned client release.

## Archive limits

The reader opens a regular file, reads it without extracting entries, and enforces these limits:

| Limit | Value |
| --- | --- |
| Compressed archive | 64 MiB |
| Expanded archive | 96 MiB |
| `manifest.json` | 256 KiB |
| `summary.txt` | 2 MiB |
| `findings.json` | 8 MiB |
| `evidence/capture.json` | 64 MiB |
| JSON nesting | 64 levels |

The reader rejects unexpected paths, duplicate entries, links, non-regular entries, PAX extensions, missing files,
invalid gzip checksums, concatenated gzip streams, trailing nonzero tar data, invalid UTF-8, duplicate JSON keys, unknown
JSON fields in the manifest or capture, mismatched target identity, and unsupported versions. These checks validate
format and internal consistency. They do not authenticate the bundle's source.

Synthetic command and archive tests cover replay, privacy exclusions, partial and
interrupted collection, file publication, output failures, and hostile inputs. They do not qualify additional operator
versions, resource types, lifecycle actions, or nonempty restore correlation against a live operator.

See [read-only restore qualification](doctor.md#read-only-restore-qualification) for the scope of restore
observations and [compatibility](compatibility.md#restore-observation) for the tested baselines.
