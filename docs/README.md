# Use the KubeBao CLI

Use `kubebao` to find out what an operator last reported and whether that evidence meets a specific requirement.
The CLI is optional. You can install and operate either operator with Kubernetes tools alone. You do not need
the console or both operators.

## Choose a task

| Goal | Start here | What you need |
| --- | --- | --- |
| Check a cluster or its latest backup test | [Inspect a cluster](status.md) | A lifecycle operator and an `OpenBaoCluster` |
| Investigate an incomplete or unhealthy cluster | [Diagnose a cluster](doctor.md) | Permission to read related workloads and restores |
| Review a case offline | [Collect or open a support bundle](support-bundles.md) | A cluster for collection or an existing archive for replay |
| Check the result of a restart | [Continue observation](controls.md#continue-observation) | The original request file and Kubernetes read access |
| Inspect a connection or policy | [Check applied configuration](config.md) | A namespaced connection or policy managed by the configuration operator |
| Verify the handoff of an existing policy | [Check an adoption](adoption.md) | A matching single-policy export inventory |
| Use a result in automation | [Handle JSON and process results](output.md) | A command-specific success condition |

## Verify the CLI and select a target

1. [Build the CLI](installation.md) and check which commands your binary provides. These commands work offline.

   ```sh
   kubebao version -o json
   kubebao cluster --help
   kubebao config --help
   ```

   With the plugin, replace `kubebao` with `kubectl kubebao`. Keep all flags after the command name.
   See the [command reference](commands.md) for arguments, flags and defaults.

2. Check [compatibility](compatibility.md) and [permissions](installation.md#permissions). Choose **one**
   of the following reads. Replace `staging` with a trusted kubeconfig context. Replace the example names
   with resources you can read. Use `--kubeconfig FILE` to select a specific file.

   ```sh
   kubebao cluster status prod --context staging -n security
   ```

   ```sh
   kubectl kubebao config status connection/default --context staging -n platform-config
   ```

3. Confirm the context, namespace, API group and object in the report. Stop if the target differs.
   Keep the same selection throughout the task. Examples without `--context` use the current context.
   If a read is denied, check the selection and ask the resource owner about the missing permission.

4. Use `status` for the latest report, `doctor` to investigate findings and evidence gaps, or `check` to
   test a requirement. Exit 0 from status means collection succeeded. It cannot establish availability,
   enforcement or application access. A partial list cannot establish absence.

## Know which commands can change state

Only the [cluster controls](controls.md) can submit changes to Kubernetes. Pause, resume, maintenance
and restart require separate operational decisions. Use `cluster observe` with an existing request file
to resume a wait without another submission. Support bundles and saved requests write local files.

All `config` commands are read-only. The CLI uses your Kubernetes credentials. It does not read Secrets
or log in to OpenBao. For installation, configuration changes and resource kinds beyond namespaced policies
and connections, see the Configuration operator manual in `docs/guide/README.md` in the matching operator checkout.
