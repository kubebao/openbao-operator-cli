package cli

import (
	"fmt"
	"strings"
	"time"

	"github.com/kubebao/openbao-operator-client/diagnose"
	"github.com/kubebao/openbao-operator-client/evidence"

	"github.com/kubebao/openbao-operator-cli/internal/render"
)

func writeConfig(out *render.Output, output string, report configReport, verbose bool) error {
	var err error
	if output == "json" {
		err = writeJSON(out.Unstyled(), report.v1())
	} else {
		_, err = out.WriteString(configText(report, verbose, out.Width()))
	}
	if err != nil {
		return err
	}
	if report.ExitCode != 0 {
		return commandResult{code: report.ExitCode, message: "config result: " + displayReason(report.Reason)}
	}
	return nil
}

func configText(report configReport, verbose bool, width int) string {
	title := render.Status(render.Unknown, "Incomplete assessment")
	switch diagnose.ConfigState(report.ResultCode) {
	case "not_found":
		title = report.headline()
	case diagnose.ConfigMatching:
		title = render.Status(render.Good, "Policy matches at last reported sync")
	case diagnose.ConfigChanges:
		title = render.Status(render.Warn, "Policy difference")
	case diagnose.ConfigBlocked:
		title = render.Status(render.Bad, "Adoption blocked")
	case diagnose.ConfigUnverified:
		title = render.Status(render.Warn, "Unverified inputs")
	}
	if kind, failed := report.failure(); failed != nil {
		title = render.Status(render.Bad, kind+" blocked · "+readiness(*failed))
	}
	title = report.decision(title, width)
	if report.ResultCode == string(diagnose.ConfigChanges) {
		title += "\n" + render.Wrap(policyDifference(report.Comparison), width, "  ")
	}
	fields := []render.Field{}
	add := func(label, value string) { fields = append(fields, render.Field{Label: label, Value: value}) }
	if report.ExitCode == 3 {
		add("Reason", strings.NewReplacer("_uid_", " UID ", "_id_", " ID ", "_", " ").Replace(report.Reason))
	}
	if i := report.Inventory; i != nil {
		if len(i.Items) == 1 {
			item := i.Items[0]
			add("Policy", item.Namespace+"/"+item.Name)
			add("Connection", item.Namespace+"/"+i.ConnectionName)
		}
		ns := firstNonEmpty(i.OpenBaoNamespace, "(root)")
		add("OpenBao target", ns+" · "+evidence.PolicyPath(i.Policy))
		add("Source cluster", firstNonEmpty(i.SourceClusterID, "(unknown)"))
		add("Exported", i.ExportedAt.Format(time.RFC3339))
		if _, ok := i.SelectedPolicy(); !ok {
			add("Inventory", fmt.Sprintf("items %d, skipped %d, omissions %d, failed reads %d",
				len(i.Items), i.Skipped, i.Omissions, i.FailedReads))
		}
	}
	if report.ExpectedMode != "" {
		add("Expected mode", string(report.ExpectedMode))
	}
	if p := report.Policy; p != nil {
		add("Mode", modeLabel(p.configStatus))
		fields = append(fields, report.guardFields(verbose)...)
		fields = append(fields, historyFields(report.configFacts)...)
		if p.Problem != nil {
			add("Operator problem", problemLabel(p.Problem))
		}
	}
	if c := report.Connection; c != nil && c.Problem != nil {
		add("Connection problem", problemLabel(c.Problem))
	}
	if c := report.Comparison; c != nil {
		add("Reported mode", string(c.EffectiveDriftPolicy))
		add("Reported action", string(c.Action))
		if len(c.DifferingFields) > 0 {
			add("Differing fields", strings.Join(c.DifferingFields, ", "))
		}
		if len(c.UnverifiedFields) > 0 {
			add("Unverified fields", strings.Join(c.UnverifiedFields, ", "))
		}
	}
	if report.Connection != nil && report.Connection.LastSyncTime != nil {
		add("Connection sync", report.Connection.LastSyncTime.Format(time.RFC3339))
	}
	fields = append(fields, historyFields(report.configFacts)...)
	heading := ""
	if report.Target.Selection != nil {
		heading = configHeading(report.Target, "namespace "+report.Target.Namespace, width) + "\n"
	}
	if verbose {
		fields = append(fields, configIdentityFields(report.configFacts)...)
	}
	next := ""
	switch {
	case report.Reason == "inventory_stale":
		next = render.Wrap(
			"Refresh the selected inventory in a separate directory. Keep the reviewed manifests unchanged.",
			width,
			"  ",
		) + "\n"
	case report.Target.Selection != nil && report.ExitCode != 0:
		next = report.next(width)
	}
	scope := "Kubernetes observations only. Git edits, other writers and application access are outside this check."
	return heading + title + "\n" + report.guardSummary(width) + render.FitFields(fields, "  ", width) +
		render.CollectionInventory(report.Collection, verbose, "  ", width) +
		"\n" + next + render.Faint(render.Wrap(scope, width, "  ")) + "\n"
}

func configIdentityFields(f configFacts) []render.Field {
	var fields []render.Field
	add := func(label string, s configStatus) {
		fields = append(fields,
			render.Field{Label: label + " UID", Value: s.UID},
			render.Field{Label: label + " generation", Value: numberOrUnknown(s.Generation) + " · status " +
				numberOrUnknown(s.ObservedGeneration) + " · Ready " + numberOrUnknown(s.ReadyGeneration)},
		)
	}
	if f.Policy != nil {
		add("Policy", f.Policy.configStatus)
	}
	if f.Connection != nil {
		add("Connection", f.Connection.configStatus)
	}
	return fields
}
