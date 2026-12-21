package cli

import (
	"github.com/spf13/cobra"

	"github.com/kubebao/openbao-operator-cli/internal/buildinfo"
	"github.com/kubebao/openbao-operator-cli/internal/collect"
	"github.com/kubebao/openbao-operator-cli/internal/evidence"
	"github.com/kubebao/openbao-operator-cli/internal/status"
)

// listReport is the command envelope for list. Each cluster carries its projected observation and status attention.
type listReport struct {
	envelope
	AllNamespaces bool            `json:"allNamespaces"`
	Clusters      []listedCluster `json:"clusters"`
}

type listedCluster struct {
	Namespace      string                `json:"namespace"`
	Name           string                `json:"name"`
	UID            string                `json:"uid"`
	ValidationPath string                `json:"validationPath,omitempty"`
	Observation    *evidence.Observation `json:"observation"`
}

func makeListReport(list evidence.ClusterList) listReport {
	scope := reportScope{
		reportInterval: reportInterval{
			list.StartedAt,
			list.CompletedAt,
		},
		Target:     reportTarget{Target: list.Target},
		Collection: list.Collection,
	}
	report := listReport{
		envelope:      newEnvelope("cluster list", scope, list.ResultCode),
		AllNamespaces: list.AllNamespaces, Clusters: []listedCluster{},
	}
	for _, snapshot := range list.Clusters {
		cluster := makeStatusReport(snapshot)
		report.Findings = append(report.Findings, cluster.Findings...)
		report.missing(cluster.MissingEvidence...)
		if cluster.ExitCode == 3 && report.ExitCode == 0 {
			report.incomplete("invalid_resource")
		}
		report.Clusters = append(report.Clusters, listedCluster{
			Namespace: snapshot.Target.Namespace, Name: snapshot.Target.Name, UID: snapshot.Target.UID,
			ValidationPath: cluster.ValidationPath, Observation: cluster.Observation,
		})
	}
	return report
}

func newListCommand(info buildinfo.Info, term *terminal) *cobra.Command {
	options := term.access(info)
	var display displayOptions
	allNamespaces := false
	command := &cobra.Command{
		Use:     "list",
		Aliases: []string{"ls"},
		Short:   "List OpenBao clusters and what the operator reports for each",
		Long: "List the OpenBaoClusters in a namespace, or in every namespace with --all-namespaces, with\n" +
			"their version, voter readiness, availability, controls, backup age, and status attention.\n\n" +
			"List reads only OpenBaoCluster resources. It needs list permission on openbaoclusters in the\n" +
			"selected namespace, or across the cluster with --all-namespaces.",
		Example: "  kubebao cluster list -n security\n" +
			"  kubebao cluster list -A\n" +
			"  kubebao cluster list -A -o json | jq -r '.clusters[].name'",
		Args: cobra.NoArgs,
		RunE: func(command *cobra.Command, _ []string) error {
			if err := display.validate(); err != nil {
				return err
			}
			client, err := collect.NewListClient(options)
			if err != nil {
				return err
			}
			report := makeListReport(client.List(command.Context(), allNamespaces))
			out := term.stdout(command)
			if display.output == "json" {
				err = writeJSON(out.Unstyled(), report)
			} else {
				view := listView(report, out.Width())
				view.Verbose = display.verbose
				err = status.WriteList(out, view)
			}
			if err != nil {
				return err
			}
			if report.ExitCode != 0 {
				return commandResult{code: report.ExitCode, message: "list result: " + report.ResultCode}
			}
			return nil
		},
	}
	addKubernetesFlags(command, &options)
	command.Flags().BoolVarP(&allNamespaces, "all-namespaces", "A", false, "List clusters in every namespace")
	display.addFlags(command)
	command.MarkFlagsMutuallyExclusive("namespace", "all-namespaces")
	return command
}

func listView(report listReport, width int) status.ListView {
	view := status.ListView{
		Target: report.Target.Target, AllNamespaces: report.AllNamespaces, ResultCode: report.ResultCode,
		Collection: report.Collection, Width: width, CompletedAt: report.CompletedAt,
	}
	for _, c := range report.Clusters {
		view.Rows = append(view.Rows, status.ListRow{
			Namespace: c.Namespace, Name: c.Name, UID: c.UID, Observation: c.Observation, Rejected: c.ValidationPath != "",
		})
	}
	return view
}
