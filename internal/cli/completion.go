package cli

import (
	"context"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/kubebao/openbao-operator-cli/internal/collect"
)

// completionTimeout bounds the cluster list read behind shell completion so a slow API never blocks the shell.
const completionTimeout = 5 * time.Second

// completeClusterNames completes the NAME argument with clusters in the namespace that the
// --kubeconfig, --context, --namespace, and --api-group flags select. Failures complete nothing.
func completeClusterNames(options *collect.Options) cobra.CompletionFunc {
	return func(command *cobra.Command, args []string, toComplete string) ([]cobra.Completion, cobra.ShellCompDirective) {
		if len(args) > 0 {
			return nil, cobra.ShellCompDirectiveNoFileComp
		}
		access := *options
		access.Name = ""
		access.RequestTimeout = min(access.RequestTimeout, completionTimeout)
		client, err := collect.NewListClient(access)
		if err != nil {
			return nil, cobra.ShellCompDirectiveNoFileComp
		}
		ctx := command.Context()
		if ctx == nil {
			ctx = context.Background()
		}
		report := makeListReport(client.List(ctx, false))
		if report.ExitCode != 0 {
			return nil, cobra.ShellCompDirectiveNoFileComp
		}
		completions := []cobra.Completion{}
		for _, c := range report.Clusters {
			if !strings.HasPrefix(c.Name, toComplete) {
				continue
			}
			description := ""
			if o := c.Observation; o != nil {
				parts := []string{}
				if version := firstNonEmpty(o.ObservedVersion, o.DesiredVersion); version != "" {
					parts = append(parts, "OpenBao "+version)
				}
				if o.Paused != nil && *o.Paused {
					parts = append(parts, "paused")
				}
				if o.MaintenanceEnabled != nil && *o.MaintenanceEnabled {
					parts = append(parts, "maintenance")
				}
				description = strings.Join(parts, ", ")
			}
			completions = append(completions, cobra.CompletionWithDesc(c.Name, description))
		}
		return completions, cobra.ShellCompDirectiveNoFileComp
	}
}

// completeContexts completes --context from the selected kubeconfig without contacting a cluster.
func completeContexts(options *collect.Options) cobra.CompletionFunc {
	return func(*cobra.Command, []string, string) ([]cobra.Completion, cobra.ShellCompDirective) {
		names, err := collect.Contexts(options.Kubeconfig)
		if err != nil {
			return nil, cobra.ShellCompDirectiveNoFileComp
		}
		return names, cobra.ShellCompDirectiveNoFileComp
	}
}

func completeOutput(command *cobra.Command) {
	_ = command.RegisterFlagCompletionFunc("output", cobra.FixedCompletions([]cobra.Completion{"text", "json"},
		cobra.ShellCompDirectiveNoFileComp))
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if value != "" {
			return value
		}
	}
	return ""
}

// Complete the kind locally. A name prefix requests only that kind's bounded
// LIST in the selected namespace. Named commands never depend on completion.
func completeConfigName(options *collect.Options, policyOnly bool) cobra.CompletionFunc {
	return func(command *cobra.Command, args []string, prefix string) ([]cobra.Completion, cobra.ShellCompDirective) {
		if len(args) != 0 {
			return nil, cobra.ShellCompDirectiveNoFileComp
		}
		kinds := []string{"policy/", "policies/"}
		if !policyOnly {
			kinds = append(kinds, "connection/", "connections/")
		}
		var matches []cobra.Completion
		for _, kind := range kinds {
			if rest, ok := strings.CutPrefix(prefix, kind); ok {
				resource := collect.Policy
				if kind == "connection/" || kind == "connections/" {
					resource = collect.Connection
				}
				return configNames(command, *options, resource, kind, rest), cobra.ShellCompDirectiveNoFileComp
			}
			if strings.HasPrefix(kind, prefix) {
				matches = append(matches, kind)
			}
		}
		return matches, cobra.ShellCompDirectiveNoSpace | cobra.ShellCompDirectiveNoFileComp
	}
}

func completeConnection(options *collect.Options) cobra.CompletionFunc {
	return func(command *cobra.Command, _ []string, prefix string) ([]cobra.Completion, cobra.ShellCompDirective) {
		return configNames(command, *options, collect.Connection, "", prefix), cobra.ShellCompDirectiveNoFileComp
	}
}

func configNames(command *cobra.Command, access collect.Options, kind collect.ConfigKind, prefix, fragment string) []cobra.Completion {
	access.Name = ""
	access.RequestTimeout = min(access.RequestTimeout, completionTimeout)
	ctx := command.Context()
	if ctx == nil {
		ctx = context.Background()
	}
	s, err := collect.ConfigList(ctx, access, kind, false)
	if err != nil || s.ResultCode != "completed" {
		return nil
	}
	var names []cobra.Completion
	add := func(name string) {
		if strings.HasPrefix(name, fragment) {
			names = append(names, prefix+name)
		}
	}
	for _, policy := range s.Policies.Observations {
		add(policy.Reference.Identity.Name)
	}
	for _, connection := range s.Connections.Observations {
		add(connection.Reference.Identity.Name)
	}
	return names
}
