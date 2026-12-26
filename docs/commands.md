# Command reference

Use `kubebao` or replace it with `kubectl kubebao`. Pass flags after the command.
Brackets mark optional arguments. A vertical bar separates choices. An em dash means no fixed value.
See [first steps](README.md), [output and exit codes](output.md) and [cluster controls](controls.md)
before submitting a change.

<!-- Generated from the command tree by make generate-reference. -->

## kubebao

Inspect OpenBao clusters and configuration through Kubernetes

```text
kubebao [flags]
```

| Flag | Type | Default | Description |
| --- | --- | --- | --- |
| `--color` | string | `auto` | Use colour in text output: auto, always, or never; auto honours NO_COLOR |
| `--help`, `-h` | bool | `false` | help for kubebao |
| `--version` | bool | `false` | Print the kubebao version |

## kubebao cluster

Inspect OpenBao clusters and submit guarded lifecycle changes

```text
kubebao cluster [flags]
```

| Flag | Type | Default | Description |
| --- | --- | --- | --- |
| `--color` | string | `auto` | Use colour in text output: auto, always, or never; auto honours NO_COLOR |
| `--help`, `-h` | bool | `false` | help for cluster |

## kubebao cluster check

Check availability or the last completed restore test

```text
kubebao cluster check NAME --require available|latest-backup-tested [flags]
```

| Flag | Type | Default | Description |
| --- | --- | --- | --- |
| `--api-group` | string | — | Select kubebao.org or openbao.org; required if both APIs are served |
| `--color` | string | `auto` | Use colour in text output: auto, always, or never; auto honours NO_COLOR |
| `--context` | string | — | Kubernetes context; defaults to the current context |
| `--help`, `-h` | bool | `false` | help for check |
| `--kubeconfig` | string | — | Path to kubeconfig; defaults to standard kubeconfig loading |
| `--namespace`, `-n` | string | — | Namespace; defaults to the selected context namespace |
| `--output`, `-o` | string | `text` | Output format: text or json |
| `--poll-interval` | duration | `2s` | Delay between collections. Minimum 100ms |
| `--request-timeout` | duration | `30s` | Timeout for Kubernetes evidence collection |
| `--require` | string | — | Required assertion: available or latest-backup-tested |
| `--verbose`, `-v` | bool | `false` | Include identities, evidence fields, and interpretation limits |
| `--wait` | bool | `false` | Wait for the selected revision. Stop on a changed target or a failed read |
| `--wait-timeout` | duration | `2m0s` | Maximum time to observe the selected revision |

## kubebao cluster doctor

Diagnose a cluster from live or bundled evidence

```text
kubebao cluster doctor [NAME] [--bundle FILE] [flags]
```

| Flag | Type | Default | Description |
| --- | --- | --- | --- |
| `--api-group` | string | — | Select kubebao.org or openbao.org; required if both APIs are served |
| `--bundle` | string | — | Diagnose a local support bundle without cluster access |
| `--color` | string | `auto` | Use colour in text output: auto, always, or never; auto honours NO_COLOR |
| `--context` | string | — | Kubernetes context; defaults to the current context |
| `--fail-on` | string | `warning` | Finding threshold for exit code 2: info, warning, error, or none |
| `--help`, `-h` | bool | `false` | help for doctor |
| `--kubeconfig` | string | — | Path to kubeconfig; defaults to standard kubeconfig loading |
| `--max-backup-age` | duration | `0s` | Declared maximum backup age; omit to skip age evaluation (for example, 48h) |
| `--namespace`, `-n` | string | — | Namespace; defaults to the selected context namespace |
| `--output`, `-o` | string | `text` | Output format: text or json |
| `--request-timeout` | duration | `30s` | Timeout for Kubernetes evidence collection |
| `--verbose`, `-v` | bool | `false` | Include evidence references, rule coverage, and successful collection steps |

## kubebao cluster list

List OpenBao clusters and what the operator reports for each

```text
kubebao cluster list [flags]
```

Also accepts ls.

| Flag | Type | Default | Description |
| --- | --- | --- | --- |
| `--all-namespaces`, `-A` | bool | `false` | List clusters in every namespace |
| `--api-group` | string | — | Select kubebao.org or openbao.org; required if both APIs are served |
| `--color` | string | `auto` | Use colour in text output: auto, always, or never; auto honours NO_COLOR |
| `--context` | string | — | Kubernetes context; defaults to the current context |
| `--help`, `-h` | bool | `false` | help for list |
| `--kubeconfig` | string | — | Path to kubeconfig; defaults to standard kubeconfig loading |
| `--namespace`, `-n` | string | — | Namespace; defaults to the selected context namespace |
| `--output`, `-o` | string | `text` | Output format: text or json |
| `--request-timeout` | duration | `30s` | Timeout for Kubernetes evidence collection |
| `--verbose`, `-v` | bool | `false` | Include identities, evidence fields, and interpretation limits |

## kubebao cluster maintenance

Enable or disable maintenance mode

```text
kubebao cluster maintenance [flags]
```

| Flag | Type | Default | Description |
| --- | --- | --- | --- |
| `--color` | string | `auto` | Use colour in text output: auto, always, or never; auto honours NO_COLOR |
| `--help`, `-h` | bool | `false` | help for maintenance |

## kubebao cluster maintenance disable

Disable maintenance mode for a cluster

```text
kubebao cluster maintenance disable NAME [flags]
```

| Flag | Type | Default | Description |
| --- | --- | --- | --- |
| `--api-group` | string | — | Select kubebao.org or openbao.org; required if both APIs are served |
| `--color` | string | `auto` | Use colour in text output: auto, always, or never; auto honours NO_COLOR |
| `--context` | string | — | Kubernetes context; defaults to the current context |
| `--dry-run` | bool | `false` | Validate through API server dry-run without persisting the change |
| `--help`, `-h` | bool | `false` | help for disable |
| `--kubeconfig` | string | — | Path to kubeconfig; defaults to standard kubeconfig loading |
| `--namespace`, `-n` | string | — | Namespace; defaults to the selected context namespace |
| `--output`, `-o` | string | `text` | Output format: text or json |
| `--poll-interval` | duration | `2s` | Delay between collections. Minimum 100ms |
| `--request-file` | string | — | Save the original request before submission for later read-only observation; never overwrite |
| `--request-timeout` | duration | `30s` | Timeout for Kubernetes evidence collection |
| `--wait` | bool | `false` | Wait until later evidence shows the operator applied the change |
| `--wait-timeout` | duration | `2m0s` | Maximum time to wait after submission |

## kubebao cluster maintenance enable

Enable maintenance mode for a cluster

```text
kubebao cluster maintenance enable NAME [flags]
```

| Flag | Type | Default | Description |
| --- | --- | --- | --- |
| `--api-group` | string | — | Select kubebao.org or openbao.org; required if both APIs are served |
| `--color` | string | `auto` | Use colour in text output: auto, always, or never; auto honours NO_COLOR |
| `--context` | string | — | Kubernetes context; defaults to the current context |
| `--dry-run` | bool | `false` | Validate through API server dry-run without persisting the change |
| `--help`, `-h` | bool | `false` | help for enable |
| `--kubeconfig` | string | — | Path to kubeconfig; defaults to standard kubeconfig loading |
| `--namespace`, `-n` | string | — | Namespace; defaults to the selected context namespace |
| `--output`, `-o` | string | `text` | Output format: text or json |
| `--poll-interval` | duration | `2s` | Delay between collections. Minimum 100ms |
| `--request-file` | string | — | Save the original request before submission for later read-only observation; never overwrite |
| `--request-timeout` | duration | `30s` | Timeout for Kubernetes evidence collection |
| `--wait` | bool | `false` | Wait until later evidence shows the operator applied the change |
| `--wait-timeout` | duration | `2m0s` | Maximum time to wait after submission |

## kubebao cluster observe

Verify a saved control request with reads only

```text
kubebao cluster observe --request-file FILE [flags]
```

| Flag | Type | Default | Description |
| --- | --- | --- | --- |
| `--api-group` | string | — | API group from the saved request; supplied values must match |
| `--color` | string | `auto` | Use colour in text output: auto, always, or never; auto honours NO_COLOR |
| `--context` | string | — | Kubernetes context; defaults to the current context |
| `--help`, `-h` | bool | `false` | help for observe |
| `--kubeconfig` | string | — | Path to kubeconfig; defaults to standard kubeconfig loading |
| `--namespace`, `-n` | string | — | Namespace from the saved request; supplied values must match |
| `--output`, `-o` | string | `text` | Output format: text or json |
| `--poll-interval` | duration | `2s` | Delay between collections. Minimum 100ms |
| `--request-file` | string | — | Original request file created before submission |
| `--request-timeout` | duration | `30s` | Timeout for Kubernetes evidence collection |
| `--wait` | bool | `false` | Poll with reads until the saved request is observed or blocked |
| `--wait-timeout` | duration | `2m0s` | Maximum duration of observation |

## kubebao cluster pause

Pause operator reconciliation for a cluster

```text
kubebao cluster pause NAME [flags]
```

| Flag | Type | Default | Description |
| --- | --- | --- | --- |
| `--api-group` | string | — | Select kubebao.org or openbao.org; required if both APIs are served |
| `--color` | string | `auto` | Use colour in text output: auto, always, or never; auto honours NO_COLOR |
| `--context` | string | — | Kubernetes context; defaults to the current context |
| `--dry-run` | bool | `false` | Validate through API server dry-run without persisting the change |
| `--help`, `-h` | bool | `false` | help for pause |
| `--kubeconfig` | string | — | Path to kubeconfig; defaults to standard kubeconfig loading |
| `--namespace`, `-n` | string | — | Namespace; defaults to the selected context namespace |
| `--output`, `-o` | string | `text` | Output format: text or json |
| `--poll-interval` | duration | `2s` | Delay between collections. Minimum 100ms |
| `--request-file` | string | — | Save the original request before submission for later read-only observation; never overwrite |
| `--request-timeout` | duration | `30s` | Timeout for Kubernetes evidence collection |
| `--wait` | bool | `false` | Wait until later evidence shows the operator applied the change |
| `--wait-timeout` | duration | `2m0s` | Maximum time to wait after submission |

## kubebao cluster restart

Request a rolling restart managed by the operator

```text
kubebao cluster restart NAME [flags]
```

| Flag | Type | Default | Description |
| --- | --- | --- | --- |
| `--api-group` | string | — | Select kubebao.org or openbao.org; required if both APIs are served |
| `--color` | string | `auto` | Use colour in text output: auto, always, or never; auto honours NO_COLOR |
| `--context` | string | — | Kubernetes context; defaults to the current context |
| `--dry-run` | bool | `false` | Validate through API server dry-run without persisting the change |
| `--help`, `-h` | bool | `false` | help for restart |
| `--kubeconfig` | string | — | Path to kubeconfig; defaults to standard kubeconfig loading |
| `--namespace`, `-n` | string | — | Namespace; defaults to the selected context namespace |
| `--output`, `-o` | string | `text` | Output format: text or json |
| `--poll-interval` | duration | `2s` | Delay between collections. Minimum 100ms |
| `--request-file` | string | — | Save the original request before submission for later read-only observation; never overwrite |
| `--request-timeout` | duration | `30s` | Timeout for Kubernetes evidence collection |
| `--wait` | bool | `false` | Wait until later evidence shows the operator applied the change |
| `--wait-timeout` | duration | `2m0s` | Maximum time to wait after submission |

## kubebao cluster resume

Resume operator reconciliation for a cluster

```text
kubebao cluster resume NAME [flags]
```

| Flag | Type | Default | Description |
| --- | --- | --- | --- |
| `--api-group` | string | — | Select kubebao.org or openbao.org; required if both APIs are served |
| `--color` | string | `auto` | Use colour in text output: auto, always, or never; auto honours NO_COLOR |
| `--context` | string | — | Kubernetes context; defaults to the current context |
| `--dry-run` | bool | `false` | Validate through API server dry-run without persisting the change |
| `--help`, `-h` | bool | `false` | help for resume |
| `--kubeconfig` | string | — | Path to kubeconfig; defaults to standard kubeconfig loading |
| `--namespace`, `-n` | string | — | Namespace; defaults to the selected context namespace |
| `--output`, `-o` | string | `text` | Output format: text or json |
| `--poll-interval` | duration | `2s` | Delay between collections. Minimum 100ms |
| `--request-file` | string | — | Save the original request before submission for later read-only observation; never overwrite |
| `--request-timeout` | duration | `30s` | Timeout for Kubernetes evidence collection |
| `--wait` | bool | `false` | Wait until later evidence shows the operator applied the change |
| `--wait-timeout` | duration | `2m0s` | Maximum time to wait after submission |

## kubebao cluster status

Show what the operator reports for a cluster

```text
kubebao cluster status NAME [flags]
```

| Flag | Type | Default | Description |
| --- | --- | --- | --- |
| `--api-group` | string | — | Select kubebao.org or openbao.org; required if both APIs are served |
| `--color` | string | `auto` | Use colour in text output: auto, always, or never; auto honours NO_COLOR |
| `--context` | string | — | Kubernetes context; defaults to the current context |
| `--help`, `-h` | bool | `false` | help for status |
| `--kubeconfig` | string | — | Path to kubeconfig; defaults to standard kubeconfig loading |
| `--namespace`, `-n` | string | — | Namespace; defaults to the selected context namespace |
| `--output`, `-o` | string | `text` | Output format: text or json |
| `--poll-interval` | duration | `2s` | Delay between collections. Minimum 100ms |
| `--request-timeout` | duration | `30s` | Timeout for Kubernetes evidence collection |
| `--verbose`, `-v` | bool | `false` | Include identities, evidence fields, and interpretation limits |
| `--watch`, `-w` | bool | `false` | Refresh the same UID until interrupted or collection fails. JSON uses one line per sample |

## kubebao cluster support-bundle

Save diagnostic evidence to a local archive

```text
kubebao cluster support-bundle NAME --output-file FILE [flags]
```

| Flag | Type | Default | Description |
| --- | --- | --- | --- |
| `--api-group` | string | — | Select kubebao.org or openbao.org; required if both APIs are served |
| `--color` | string | `auto` | Use colour in text output: auto, always, or never; auto honours NO_COLOR |
| `--context` | string | — | Kubernetes context; defaults to the current context |
| `--help`, `-h` | bool | `false` | help for support-bundle |
| `--kubeconfig` | string | — | Path to kubeconfig; defaults to standard kubeconfig loading |
| `--max-backup-age` | duration | `0s` | Declared maximum backup age; omit to skip age evaluation (for example, 48h) |
| `--namespace`, `-n` | string | — | Namespace; defaults to the selected context namespace |
| `--output`, `-o` | string | `text` | Result format: text or json |
| `--output-file` | string | — | Local archive destination (required) |
| `--overwrite` | bool | `false` | Replace an existing regular output file |
| `--request-timeout` | duration | `30s` | Timeout for Kubernetes evidence collection |

## kubebao completion

Generate the autocompletion script for the specified shell

```text
kubebao completion [flags]
```

| Flag | Type | Default | Description |
| --- | --- | --- | --- |
| `--color` | string | `auto` | Use colour in text output: auto, always, or never; auto honours NO_COLOR |
| `--help`, `-h` | bool | `false` | help for completion |

## kubebao completion bash

Generate the autocompletion script for bash

```text
kubebao completion bash
```

| Flag | Type | Default | Description |
| --- | --- | --- | --- |
| `--color` | string | `auto` | Use colour in text output: auto, always, or never; auto honours NO_COLOR |
| `--help`, `-h` | bool | `false` | help for bash |
| `--no-descriptions` | bool | `false` | disable completion descriptions |

## kubebao completion fish

Generate the autocompletion script for fish

```text
kubebao completion fish [flags]
```

| Flag | Type | Default | Description |
| --- | --- | --- | --- |
| `--color` | string | `auto` | Use colour in text output: auto, always, or never; auto honours NO_COLOR |
| `--help`, `-h` | bool | `false` | help for fish |
| `--no-descriptions` | bool | `false` | disable completion descriptions |

## kubebao completion powershell

Generate the autocompletion script for powershell

```text
kubebao completion powershell [flags]
```

| Flag | Type | Default | Description |
| --- | --- | --- | --- |
| `--color` | string | `auto` | Use colour in text output: auto, always, or never; auto honours NO_COLOR |
| `--help`, `-h` | bool | `false` | help for powershell |
| `--no-descriptions` | bool | `false` | disable completion descriptions |

## kubebao completion zsh

Generate the autocompletion script for zsh

```text
kubebao completion zsh [flags]
```

| Flag | Type | Default | Description |
| --- | --- | --- | --- |
| `--color` | string | `auto` | Use colour in text output: auto, always, or never; auto honours NO_COLOR |
| `--help`, `-h` | bool | `false` | help for zsh |
| `--no-descriptions` | bool | `false` | disable completion descriptions |

## kubebao config

Inspect namespaced OpenBao policies and connections (read-only)

```text
kubebao config [flags]
```

| Flag | Type | Default | Description |
| --- | --- | --- | --- |
| `--color` | string | `auto` | Use colour in text output: auto, always, or never; auto honours NO_COLOR |
| `--help`, `-h` | bool | `false` | help for config |

## kubebao config adoption

Compare a selected policy export or verify a GitOps handoff

```text
kubebao config adoption [flags]
```

| Flag | Type | Default | Description |
| --- | --- | --- | --- |
| `--color` | string | `auto` | Use colour in text output: auto, always, or never; auto honours NO_COLOR |
| `--help`, `-h` | bool | `false` | help for adoption |

## kubebao config adoption compare

Inspect the reported comparison for one applied OpenBaoPolicy

```text
kubebao config adoption compare --inventory FILE [flags]
```

| Flag | Type | Default | Description |
| --- | --- | --- | --- |
| `--color` | string | `auto` | Use colour in text output: auto, always, or never; auto honours NO_COLOR |
| `--context` | string | — | Kubernetes context; defaults to the current context |
| `--help`, `-h` | bool | `false` | help for compare |
| `--inventory` | string | — | Selected policy inventory JSON file from openbao-config export |
| `--kubeconfig` | string | — | Path to kubeconfig; defaults to standard kubeconfig loading |
| `--max-age` | duration | `30m0s` | Maximum age of the export and both operator syncs |
| `--namespace`, `-n` | string | — | Namespace; defaults to the selected context namespace |
| `--output`, `-o` | string | `text` | Output format: text or json |
| `--request-timeout` | duration | `30s` | Timeout for Kubernetes evidence collection |
| `--verbose`, `-v` | bool | `false` | Include read scopes, generation acknowledgements, and UIDs |

## kubebao config adoption verify

Verify a matching policy in the requested effective mode

```text
kubebao config adoption verify --inventory FILE --mode Observe|Enforce [flags]
```

| Flag | Type | Default | Description |
| --- | --- | --- | --- |
| `--color` | string | `auto` | Use colour in text output: auto, always, or never; auto honours NO_COLOR |
| `--context` | string | — | Kubernetes context; defaults to the current context |
| `--help`, `-h` | bool | `false` | help for verify |
| `--inventory` | string | — | Selected policy inventory JSON file from openbao-config export |
| `--kubeconfig` | string | — | Path to kubeconfig; defaults to standard kubeconfig loading |
| `--max-age` | duration | `30m0s` | Maximum age of the export and both operator syncs |
| `--mode` | string | — | Required effective drift policy: Observe or Enforce |
| `--namespace`, `-n` | string | — | Namespace; defaults to the selected context namespace |
| `--output`, `-o` | string | `text` | Output format: text or json |
| `--request-timeout` | duration | `30s` | Timeout for Kubernetes evidence collection |
| `--verbose`, `-v` | bool | `false` | Include read scopes, generation acknowledgements, and UIDs |

## kubebao config check

Check the applied policy against a selected connection

```text
kubebao config check policy/NAME --connection NAME --require match|established [flags]
```

| Flag | Type | Default | Description |
| --- | --- | --- | --- |
| `--color` | string | `auto` | Use colour in text output: auto, always, or never; auto honours NO_COLOR |
| `--connection` | string | — | Check the policy against this connection in the same namespace |
| `--context` | string | — | Kubernetes context; defaults to the current context |
| `--help`, `-h` | bool | `false` | help for check |
| `--kubeconfig` | string | — | Path to kubeconfig; defaults to standard kubeconfig loading |
| `--max-age` | duration | `30m0s` | Maximum age of each operator sync |
| `--namespace`, `-n` | string | — | Namespace; defaults to the selected context namespace |
| `--output`, `-o` | string | `text` | Output format: text or json |
| `--poll-interval` | duration | `2s` | Delay between collections. Minimum 100ms |
| `--request-timeout` | duration | `30s` | Timeout for Kubernetes evidence collection |
| `--require` | string | — | Required assertion: match or established |
| `--verbose`, `-v` | bool | `false` | Include identities, evidence fields, and interpretation limits |
| `--wait` | bool | `false` | Wait for the selected revision. Stop on a changed target or a failed read |
| `--wait-timeout` | duration | `2m0s` | Maximum time to observe the selected revision |

## kubebao config doctor

Diagnose a named policy or connection from Kubernetes reports

```text
kubebao config doctor policy/NAME|connection/NAME [flags]
```

| Flag | Type | Default | Description |
| --- | --- | --- | --- |
| `--color` | string | `auto` | Use colour in text output: auto, always, or never; auto honours NO_COLOR |
| `--connection` | string | — | Check the policy against this connection in the same namespace |
| `--context` | string | — | Kubernetes context; defaults to the current context |
| `--dependents` | bool | `false` | List policies in the selected connection's namespace |
| `--fail-on` | string | `warning` | Finding threshold for exit code 2: info, warning, error, or none |
| `--help`, `-h` | bool | `false` | help for doctor |
| `--kubeconfig` | string | — | Path to kubeconfig; defaults to standard kubeconfig loading |
| `--max-age` | duration | `30m0s` | Maximum age of each operator sync |
| `--namespace`, `-n` | string | — | Namespace; defaults to the selected context namespace |
| `--output`, `-o` | string | `text` | Output format: text or json |
| `--request-timeout` | duration | `30s` | Timeout for Kubernetes evidence collection |
| `--verbose`, `-v` | bool | `false` | Include identities, evidence fields, and interpretation limits |

## kubebao config list

List policies or connections in the selected namespace

```text
kubebao config list [flags]
```

| Flag | Type | Default | Description |
| --- | --- | --- | --- |
| `--color` | string | `auto` | Use colour in text output: auto, always, or never; auto honours NO_COLOR |
| `--help`, `-h` | bool | `false` | help for list |

## kubebao config list connections

List namespaced connections and their last reported sync

```text
kubebao config list connections [flags]
```

Also accepts connection.

| Flag | Type | Default | Description |
| --- | --- | --- | --- |
| `--all-namespaces`, `-A` | bool | `false` | List connections in every namespace |
| `--color` | string | `auto` | Use colour in text output: auto, always, or never; auto honours NO_COLOR |
| `--context` | string | — | Kubernetes context; defaults to the current context |
| `--help`, `-h` | bool | `false` | help for connections |
| `--kubeconfig` | string | — | Path to kubeconfig; defaults to standard kubeconfig loading |
| `--max-age` | duration | `30m0s` | Maximum age of an operator sync |
| `--namespace`, `-n` | string | — | Namespace; defaults to the selected context namespace |
| `--output`, `-o` | string | `text` | Output format: text or json |
| `--request-timeout` | duration | `30s` | Timeout for Kubernetes evidence collection |
| `--verbose`, `-v` | bool | `false` | Include identities, evidence fields, and interpretation limits |

## kubebao config list policies

List namespaced policies and their last reported sync

```text
kubebao config list policies [flags]
```

Also accepts policy.

| Flag | Type | Default | Description |
| --- | --- | --- | --- |
| `--all-namespaces`, `-A` | bool | `false` | List policies in every namespace |
| `--color` | string | `auto` | Use colour in text output: auto, always, or never; auto honours NO_COLOR |
| `--context` | string | — | Kubernetes context; defaults to the current context |
| `--help`, `-h` | bool | `false` | help for policies |
| `--kubeconfig` | string | — | Path to kubeconfig; defaults to standard kubeconfig loading |
| `--max-age` | duration | `30m0s` | Maximum age of an operator sync |
| `--namespace`, `-n` | string | — | Namespace; defaults to the selected context namespace |
| `--output`, `-o` | string | `text` | Output format: text or json |
| `--request-timeout` | duration | `30s` | Timeout for Kubernetes evidence collection |
| `--verbose`, `-v` | bool | `false` | Include identities, evidence fields, and interpretation limits |

## kubebao config status

Inspect one applied policy or namespaced connection

```text
kubebao config status policy/NAME|connection/NAME [flags]
```

| Flag | Type | Default | Description |
| --- | --- | --- | --- |
| `--color` | string | `auto` | Use colour in text output: auto, always, or never; auto honours NO_COLOR |
| `--connection` | string | — | Check the policy against this connection in the same namespace |
| `--context` | string | — | Kubernetes context; defaults to the current context |
| `--help`, `-h` | bool | `false` | help for status |
| `--kubeconfig` | string | — | Path to kubeconfig; defaults to standard kubeconfig loading |
| `--max-age` | duration | `30m0s` | Maximum age of each operator sync |
| `--namespace`, `-n` | string | — | Namespace; defaults to the selected context namespace |
| `--output`, `-o` | string | `text` | Output format: text or json |
| `--poll-interval` | duration | `2s` | Delay between collections. Minimum 100ms |
| `--request-timeout` | duration | `30s` | Timeout for Kubernetes evidence collection |
| `--verbose`, `-v` | bool | `false` | Include identities, evidence fields, and interpretation limits |
| `--watch`, `-w` | bool | `false` | Refresh the same UID until interrupted or collection fails. JSON uses one line per sample |

## kubebao help

Help about any command

```text
kubebao help [command] [flags]
```

| Flag | Type | Default | Description |
| --- | --- | --- | --- |
| `--color` | string | `auto` | Use colour in text output: auto, always, or never; auto honours NO_COLOR |
| `--help`, `-h` | bool | `false` | help for help |

## kubebao version

Print CLI build information without cluster access

```text
kubebao version [flags]
```

| Flag | Type | Default | Description |
| --- | --- | --- | --- |
| `--color` | string | `auto` | Use colour in text output: auto, always, or never; auto honours NO_COLOR |
| `--help`, `-h` | bool | `false` | help for version |
| `--output`, `-o` | string | `text` | Output format: text or json |
