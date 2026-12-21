package cli

import (
	"cmp"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/kubebao/openbao-operator-client/diagnose"
	shared "github.com/kubebao/openbao-operator-client/evidence"

	"github.com/kubebao/openbao-operator-cli/internal/buildinfo"
	"github.com/kubebao/openbao-operator-cli/internal/collect"
	"github.com/kubebao/openbao-operator-cli/internal/render"
)

func newConfigList(info buildinfo.Info, term *terminal) *cobra.Command {
	list := commandGroup("list", "List policies or connections in the selected namespace")
	list.AddCommand(
		newConfigInventory(info, term, collect.Policy, "policies"),
		newConfigInventory(info, term, collect.Connection, "connections"),
	)
	return list
}

func newConfigInventory(info buildinfo.Info, term *terminal, kind collect.ConfigKind, plural string) *cobra.Command {
	access := term.access(info)
	var display displayOptions
	var all bool
	var maxAge time.Duration
	command := &cobra.Command{
		Use: plural, Short: "List namespaced " + plural + " and their last reported sync",
		Long: "List " + plural + " in one namespace or across namespaces with -A. This reads only " + string(kind) + " objects.\n" +
			"The result shows operator reports. Use a named check to verify a policy comparison.",
		Example: "  kubebao config list " + plural + " -n payments\n  kubebao config list " + plural + " -A -o json",
		Args:    cobra.NoArgs,
		RunE: func(command *cobra.Command, _ []string) error {
			if err := display.validate(); err != nil {
				return err
			}
			if maxAge <= 0 {
				return errors.New("--max-age must be positive")
			}
			s, err := collect.ConfigList(command.Context(), access, kind, all)
			if err != nil {
				return err
			}
			return writeConfigList(term.stdout(command), display, configListReportFor(commandName(command), s, all, maxAge))
		},
	}
	addAccessFlags(command, &access)
	command.Flags().BoolVarP(&all, "all-namespaces", "A", false, "List "+plural+" in every namespace")
	command.MarkFlagsMutuallyExclusive("namespace", "all-namespaces")
	command.Flags().DurationVar(&maxAge, "max-age", defaultMaxAge, "Maximum age of an operator sync")
	display.addFlags(command)
	return command
}

type configListReport struct {
	envelope
	AllNamespaces bool                `json:"allNamespaces"`
	MaxAge        string              `json:"maxAge"`
	Policies      *[]policyStatus     `json:"policies,omitempty"`
	Connections   *[]connectionStatus `json:"connections,omitempty"`
}

func configListReportFor(command string, s collect.ConfigSnapshot, all bool, maxAge time.Duration) configListReport {
	options := diagnose.ConfigOptions{ReferenceTime: s.CompletedAt, MaxAge: maxAge}
	report := configListReport{envelope: configEnvelope(command, s), AllNamespaces: all, MaxAge: maxAge.String()}
	if s.Kind == collect.Policy {
		policies := make([]policyStatus, 0, len(s.Policies.Observations))
		for _, policy := range s.Policies.Observations {
			inspection := diagnose.InspectPolicy(policy, nil, options)
			report.addFindings(inspection.Findings)
			report.missing(inspection.Missing...)
			policies = append(policies, projectConfigPolicy(policy, inspection))
		}
		slices.SortFunc(policies, func(a, b policyStatus) int { return configOrder(a.configStatus, b.configStatus) })
		report.Policies = &policies
	} else {
		connections := make([]connectionStatus, 0, len(s.Connections.Observations))
		for _, connection := range s.Connections.Observations {
			inspection := diagnose.InspectConnection(connection, options)
			report.addFindings(inspection.Findings)
			report.missing(inspection.Missing...)
			connections = append(connections, projectConfigConnection(connection, inspection))
		}
		slices.SortFunc(connections, func(a, b connectionStatus) int { return configOrder(a.configStatus, b.configStatus) })
		report.Connections = &connections
	}
	return report
}

func configOrder(a, b configStatus) int {
	return cmp.Or(strings.Compare(a.Namespace, b.Namespace), strings.Compare(a.Name, b.Name))
}

func writeConfigList(out *render.Output, display displayOptions, report configListReport) error {
	var err error
	if display.output == "json" {
		err = writeJSON(out.Unstyled(), report)
	} else {
		_, err = out.WriteString(report.text(display.verbose, out.Width()))
	}
	if err != nil {
		return err
	}
	return reportResult("list", report.Reason, report.ExitCode)
}

func (r configListReport) text(verbose bool, width int) string {
	scope := "namespace " + r.Target.Namespace
	if r.AllNamespaces {
		scope = "all namespaces"
	}
	var b strings.Builder
	b.WriteString(render.Bold(r.Target.Kind) + "  " + render.Faint(scope+" · context "+r.Target.Context+" · "+r.Target.APIGroup) + "\n\n")
	if r.ExitCode != 0 {
		b.WriteString(render.Status(render.Unknown, "Incomplete list · "+render.Humanize(r.Reason)) + "\n")
	}
	header := []string{"NAME", "READY", "LAST SYNC", "MODE", "ATTENTION"}
	if r.AllNamespaces {
		header = append([]string{"NAMESPACE"}, header...)
	}
	if verbose {
		header = append(header, "GENERATION", "UID")
	}
	var rows [][]string
	var next string
	add := func(kind string, s configStatus, attention string) {
		row := []string{
			s.Name,
			firstNonEmpty(string(s.Ready), "Unknown"),
			syncAge(s, r.CompletedAt),
			firstNonEmpty(string(s.Mode), "?"),
			attention,
		}
		if r.AllNamespaces {
			row = append([]string{s.Namespace}, row...)
		}
		if verbose {
			row = append(row, numberOrUnknown(s.Generation), s.UID)
		}
		rows = append(rows, row)
		if len(rows) == 1 {
			target := r.Target.Target
			target.Namespace = s.Namespace
			next = render.ConfigCommand(target, "status", kind+"/"+s.Name, "")
		}
	}
	if r.Policies != nil {
		for _, policy := range *r.Policies {
			add("policy", policy.configStatus, configAttention(policy.configStatus))
		}
	} else {
		for _, connection := range *r.Connections {
			add("connection", connection.configStatus, configAttention(connection.configStatus))
		}
	}
	if len(rows) == 0 && r.ExitCode == 0 {
		b.WriteString("  No " + r.Target.Kind + " objects found.\n")
	}
	b.WriteString(render.Inventory(header, rows, "  ", width))
	b.WriteString(render.CollectionTable(r.Collection, verbose, "  "))
	if r.Policies != nil && len(rows) > 0 {
		b.WriteString("  Connections were not read. Inherited modes require a named connection.\n")
	}
	b.WriteString("\n" + render.NextCommand("Inspect a reported resource", next, "  "))
	return b.String()
}

func syncAge(s configStatus, at time.Time) string {
	if s.LastSyncTime == nil || s.LastSyncTime.After(at) {
		return "unknown"
	}
	return render.Duration(at.Sub(*s.LastSyncTime)) + " ago"
}

func configAttention(s configStatus) string {
	switch {
	case s.Deleting:
		return render.Paint(render.Warn, "deleting")
	case s.Paused:
		return render.Paint(render.Warn, "paused")
	case s.Ready == shared.ConditionFalse:
		return render.Paint(render.Bad, firstNonEmpty(s.ReadyReason, "not ready"))
	case s.Freshness != shared.FreshnessFresh:
		return render.Paint(render.Unknown, "sync "+string(s.Freshness))
	case len(s.Attention) > 0:
		return render.Paint(render.Warn, s.Attention[0])
	case len(s.MissingEvidence) > 0:
		return render.Paint(render.Unknown, render.Humanize(s.MissingEvidence[0]))
	default:
		return "—"
	}
}
