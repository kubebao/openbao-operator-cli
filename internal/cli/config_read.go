package cli

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/kubebao/openbao-operator-client/diagnose"

	"github.com/kubebao/openbao-operator-cli/internal/buildinfo"
	"github.com/kubebao/openbao-operator-cli/internal/collect"
)

type configSelection struct {
	access     collect.Options
	connection string
	maxAge     time.Duration
	dependents bool
}

func (s *configSelection) addFlags(command *cobra.Command, policyOnly bool) {
	addAccessFlags(command, &s.access)
	command.Flags().DurationVar(&s.maxAge, "max-age", defaultMaxAge, "Maximum age of each operator sync")
	command.Flags().StringVar(&s.connection, "connection", "", "Check the policy against this connection in the same namespace")
	command.ValidArgsFunction = completeConfigName(&s.access, policyOnly)
	_ = command.RegisterFlagCompletionFunc("connection", completeConnection(&s.access))
}

func (s configSelection) client(command *cobra.Command, arg string, policyOnly bool) (*collect.ConfigClient, error) {
	if s.maxAge <= 0 {
		return nil, errors.New("--max-age must be positive")
	}
	if command.Flags().Changed("connection") && s.connection == "" {
		return nil, errors.New("--connection must name a connection")
	}
	prefix, name, _ := strings.Cut(arg, "/")
	var kind collect.ConfigKind
	switch prefix {
	case "policy":
		if s.dependents {
			return nil, errors.New("--dependents requires connection/NAME")
		}
		if policyOnly && s.connection == "" {
			return nil, errors.New("checking a policy requires --connection NAME")
		}
		kind = collect.Policy
	case "connection":
		if policyOnly {
			return nil, errors.New("check requires policy/NAME")
		}
		kind = collect.Connection
	default:
		return nil, errors.New("select policy/NAME or connection/NAME")
	}
	s.access.Name = name
	return collect.NewConfigClient(s.access, kind, s.connection)
}

func newConfigRead(info buildinfo.Info, term *terminal, doctor bool) *cobra.Command {
	selection := configSelection{access: term.access(info)}
	var display displayOptions
	var watch watchOptions
	var threshold string
	command := &cobra.Command{
		Use: "status policy/NAME|connection/NAME", Short: "Inspect one applied policy or namespaced connection",
		Long: "Read one OpenBaoPolicy or OpenBaoConnection. Add --connection NAME to a policy to verify\n" +
			"its binding and re-read that policy. Without this flag the connection remains unchecked.\n" +
			"A complete status read can show a fault and still exit 0. Use check for an assertion.",
		Example: "  kubebao config status policy/payments-read -n payments --connection default --watch\n" +
			"  kubebao config status connection/default -n payments",
		Args: cobra.ExactArgs(1),
		RunE: func(command *cobra.Command, args []string) error {
			if err := display.validate(); err != nil {
				return err
			}
			if doctor {
				if err := parseFailureThreshold(threshold); err != nil {
					return err
				}
			} else if err := watch.validate(command); err != nil {
				return err
			}
			client, err := selection.client(command, args[0], false)
			if err != nil {
				return err
			}
			out := term.stdout(command)
			return stream(command.Context(), watch, out, display.output, func(ctx context.Context) configReport {
				s := client.Collect(ctx, selection.dependents)
				return configInspection(commandName(command), s, selection.maxAge, selection.dependents, threshold)
			}, func(r configReport) error {
				return writeConfigInspection(out, display, r)
			})
		},
	}
	if doctor {
		command.Use = "doctor policy/NAME|connection/NAME"
		command.Short = "Diagnose a named policy or connection from Kubernetes reports"
		command.Long = "Read the named resource and report findings, missing evidence and next steps.\n" +
			"Use --connection NAME to verify a policy. Use --dependents on a connection to list policies\n" +
			"in its namespace. Only confirmed bindings identify dependents. No credentials are inspected."
		command.Example = "  kubebao config doctor connection/default -n payments --dependents\n" +
			"  kubebao config doctor policy/payments-read -n payments --connection default"
		command.Flags().BoolVar(&selection.dependents, "dependents", false, "List policies in the selected connection's namespace")
		command.Flags().StringVar(&threshold, "fail-on", "warning", "Finding threshold for exit code 2: info, warning, error, or none")
		_ = command.RegisterFlagCompletionFunc("fail-on", cobra.FixedCompletions([]cobra.Completion{"info", "warning", "error", "none"},
			cobra.ShellCompDirectiveNoFileComp))
	} else {
		watch.addFlags(command)
	}
	display.addFlags(command)
	selection.addFlags(command, false)
	return command
}

func configInspection(command string, s collect.ConfigSnapshot, maxAge time.Duration, dependents bool, threshold string) configReport {
	options := diagnose.ConfigOptions{ReferenceTime: s.CompletedAt, MaxAge: maxAge}
	r := inspectConfig(command, s, options)
	if s.ConnectionName != "" {
		result := diagnose.CheckPolicy(s.Input, s.ConnectionName, options)
		r.Verification = &policyVerification{ResultCode: result.State, Reason: result.Reason}
		r.missing(result.Missing...)
		r.addFindings(result.Findings)
	}
	if dependents {
		r.dependents(s, options)
	}
	if threshold != "" {
		r.FailureThreshold = threshold
		for _, gap := range r.MissingEvidence {
			if gap == "mode_unconfirmed" && r.Policy != nil && r.Policy.DriftPolicy == "" && s.ConnectionName == "" {
				continue // A connection read was outside the requested scope.
			}
			if r.ExitCode == 0 {
				r.incomplete(gap)
			}
			break
		}
		r.applyThreshold(threshold)
	}
	return r
}

func newConfigCheck(info buildinfo.Info, term *terminal) *cobra.Command {
	selection := configSelection{access: term.access(info)}
	var options checkOptions
	command := &cobra.Command{
		Use: "check policy/NAME --connection NAME --require match", Short: "Check the applied policy against a selected connection",
		Long: "Verify the current policy comparison, connection identity, generations and sync times.\n" +
			"Each sample reads the policy, its selected namespaced connection, then the same policy.\n" +
			"Use --wait for a pending comparison. A changed target ends the wait. No export is needed.\n" +
			"Exit 2 means the operator predicts a write. Exit 3 means the comparison is inconclusive.",
		Example: "  kubebao config check policy/payments-read --connection default -n payments --require match --wait",
		Args:    cobra.ExactArgs(1),
		RunE: func(command *cobra.Command, args []string) error {
			if err := options.validate(command); err != nil {
				return err
			}
			client, err := selection.client(command, args[0], true)
			if err != nil {
				return err
			}
			return options.run(command, term, func(ctx context.Context) checkReport {
				return configCheck(client.Collect(ctx, false), selection.maxAge)
			})
		},
	}
	selection.addFlags(command, true)
	options.addFlags(command, diagnose.RequireMatch)
	return command
}

func configCheck(s collect.ConfigSnapshot, maxAge time.Duration) checkReport {
	options := diagnose.ConfigOptions{ReferenceTime: s.CompletedAt, MaxAge: maxAge}
	report := inspectConfig("config check", s, options)
	r := checkReport{
		envelope: report.envelope, configFacts: report.configFacts, Requirement: diagnose.RequireMatch,
		Selected: selectedRevision{UID: s.Target.UID, ConnectionUID: s.ConnectionUID},
	}
	if r.Policy != nil {
		r.Selected.Generation = r.Policy.Generation
	}
	if r.Connection != nil {
		r.Selected.ConnectionGeneration, r.Selected.ClusterID = r.Connection.Generation, r.Connection.ClusterID
	}
	if r.ExitCode == 0 {
		r.assess(diagnose.CheckPolicy(s.Input, s.ConnectionName, options))
	}
	return r
}
