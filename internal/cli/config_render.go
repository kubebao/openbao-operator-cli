package cli

import (
	"fmt"
	"strings"
	"time"

	"github.com/kubebao/openbao-operator-client/diagnose"
	shared "github.com/kubebao/openbao-operator-client/evidence"

	"github.com/kubebao/openbao-operator-cli/internal/collect"
	"github.com/kubebao/openbao-operator-cli/internal/doctor"
	"github.com/kubebao/openbao-operator-cli/internal/render"
)

func writeConfigInspection(out *render.Output, display displayOptions, r configReport) error {
	var err error
	if display.output == "json" {
		err = writeJSON(out.Unstyled(), r.v1())
	} else {
		_, err = out.WriteString(r.text(out.Width(), display.verbose))
	}
	if err != nil {
		return err
	}
	return reportResult("config", r.Reason, r.ExitCode)
}

func configHeading(t reportTarget, scope string, width int) string {
	name := render.Bold(t.Kind)
	if t.Name != "" {
		name = t.Kind + " " + render.Bold(t.Name)
	}
	context := ""
	if t.Context != "" {
		context = "context " + t.Context
	}
	resource := render.Parts(width, name, render.Faint(scope))
	location := render.Parts(width, render.Faint(context), render.Faint(t.APIGroup))
	if strings.Contains(resource, "\n") || strings.Contains(location, "\n") {
		return strings.TrimSuffix(resource+"\n"+location, "\n")
	}
	return render.Parts(width, resource, location)
}

func (f configFacts) decision(title string, width int) string {
	title = render.Wrap(title, width, "")
	summary := f.syncSummary()
	if summary == "" {
		return title
	}
	if render.Width(title)+3+render.Width(summary) <= width {
		return title + " · " + summary
	}
	stamp, age, _ := strings.Cut(summary, " · ")
	return title + "\n" + render.Indent(render.Parts(width-2, stamp, age), "  ")
}

func (r configReport) text(width int, verbose bool) string {
	var b strings.Builder
	b.WriteString(configHeading(r.Target, "namespace "+r.Target.Namespace, width) + "\n\n")
	b.WriteString(r.decision(r.headline(), width) + "\n")
	if r.Verification != nil {
		if r.Verification.ResultCode == diagnose.Unmet {
			b.WriteString(render.Wrap(policyDifference(r.Comparison), width, "  ") + "\n")
			if r.earlierMatch != nil {
				history := render.Parts(width-2, "Earlier match in this watch",
					fmt.Sprintf("generation %d, same target", *r.Policy.Generation), r.earlierMatch.UTC().Format(time.RFC3339))
				b.WriteString(render.Indent(history, "  ") + "\n")
			}
		} else if r.Verification.ResultCode == diagnose.Incomplete && r.Reason != r.Verification.Reason && !r.hasFailure() {
			b.WriteString(render.Wrap("Policy match · "+configReason(r.Verification.Reason), width, "  ") + "\n")
		}
	} else if r.Policy != nil && r.Target.ConnectionName == "" {
		if r.drift() {
			b.WriteString(render.Wrap("Operator report · "+policyDifference(r.Comparison), width, "  ") + "\n")
		}
		b.WriteString(render.Wrap("Connection not checked. This view uses the policy report only.", width, "  ") + "\n")
	}
	if r.Policy != nil {
		b.WriteString(r.guardSummary(width))
		b.WriteString(render.Wrap("This report does not test application access.", width, "  ") + "\n")
	}
	writeGaps(&b, r.MissingEvidence, width)
	r.writeConfigFindings(&b, r.Findings, width, verbose, r.Dependents != nil)
	b.WriteString("\n" + render.FitFields(configFields(r.configFacts, verbose), "  ", width))
	b.WriteString(render.CollectionInventory(r.Collection, verbose, "  ", width))
	b.WriteString("\n" + r.next(width))
	if r.Dependents != nil {
		b.WriteString(r.Dependents.text(width))
	}
	return b.String()
}

func (r configReport) hasFailure() bool {
	_, failed := r.failure()
	return failed != nil
}

func (r configReport) headline() string {
	if r.ExitCode == 1 {
		return render.Status(render.Bad, "Target unavailable · "+configReason(r.Reason))
	}
	if r.decisionReason() == "enforcement_held" || r.held() && r.ExitCode == 0 {
		return render.Status(render.Bad, "Policy blocked")
	}
	if kind, failed := r.failure(); failed != nil {
		return render.Status(render.Bad, kind+" blocked")
	}
	if restriction := r.restriction(); restriction != "" {
		return render.Status(render.Bad, "Blocked · "+restriction)
	}
	if r.ExitCode == 3 {
		return render.Status(render.Unknown, "Incomplete · "+configReason(r.Reason))
	}
	if r.Verification != nil {
		switch r.Verification.ResultCode {
		case diagnose.Unmet:
			return render.Status(render.Warn, "Policy difference")
		case diagnose.Incomplete:
			return render.Status(render.Unknown, "Policy match incomplete")
		case diagnose.Satisfied:
			if r.ExitCode == 2 {
				return render.Status(render.Warn, "Policy matches · findings reached the "+r.FailureThreshold+" threshold")
			}
			return render.Status(render.Good, "Policy matches at last reported sync")
		}
	}
	var s configStatus
	if r.Policy != nil {
		s = r.Policy.configStatus
	} else if r.Connection != nil {
		s = r.Connection.configStatus
	}
	switch {
	case s.Deleting:
		return render.Status(render.Warn, "Deletion in progress")
	case s.Paused:
		return render.Status(render.Warn, "Reconciliation paused")
	case r.drift():
		return render.Status(render.Warn, "Policy difference")
	case r.ExitCode == 2:
		return render.Status(render.Warn, "Findings reached the "+r.FailureThreshold+" threshold")
	case s.Ready == shared.ConditionFalse:
		return render.Status(render.Bad, "Operator reports Ready=False · "+firstNonEmpty(s.ReadyReason, "reason unknown"))
	case len(r.MissingEvidence) > 0:
		return render.Status(render.Unknown, "Incomplete evidence")
	case r.Policy != nil && r.Policy.DriftPolicy == shared.Enforce:
		return render.Status(render.Unknown, "Policy report only")
	case s.Ready == shared.ConditionTrue:
		return render.Status(render.Good, "Operator reports Ready=True · "+firstNonEmpty(s.ReadyReason, "reason unknown"))
	default:
		return render.Status(render.Unknown, "Readiness unknown")
	}
}

func (d configDependents) text(width int) string {
	var b strings.Builder
	b.WriteString("\n" + render.Heading("Policies in this namespace") + "\n")
	if !d.Complete {
		b.WriteString("  Coverage incomplete · " + render.Humanize(d.Reason) + "\n")
	} else if len(d.Confirmed)+len(d.Unverified) == 0 {
		b.WriteString("  No policies reference the selected connection.\n")
	}
	writeExclusions(&b, d.Excluded, width)
	for _, group := range []struct {
		title    string
		policies []policyStatus
	}{{"Confirmed binding", d.Confirmed}, {"Unverified binding", d.Unverified}} {
		if len(group.policies) == 0 {
			continue
		}
		fmt.Fprintf(&b, "  %s (%d)\n", group.title, len(group.policies))
		for _, policy := range group.policies {
			detail := readyLabel(policy.configStatus)
			if e := policy.Enforcement; e != nil && e.State == shared.EnforcementHeld {
				detail += " · Held · " + string(e.Reason)
			}
			if len(policy.Attention) > 0 {
				detail += " · " + strings.Join(policy.Attention, ", ")
			}
			b.WriteString(render.Indent(render.Parts(width-4, strings.Split(policy.Name+" · "+detail, " · ")...), "    ") + "\n")
		}
	}
	return b.String()
}

func problemLabel(p *shared.ConfigProblem) string {
	return string(p.Source) + "/" + string(p.Stage) + "/" + string(p.Code)
}

func (facts configFacts) findingLabel(f doctor.Finding) string {
	switch diagnose.RuleID(f.RuleID) {
	case diagnose.RuleConfigPolicy:
		// The current problem cannot label a finding about an earlier policy read.
		if f.Subsubject == "" && facts.Policy != nil && facts.Policy.Problem != nil {
			return "Policy · " + problemLabel(facts.Policy.Problem)
		}
	case diagnose.RuleConfigConnection:
		if facts.Connection != nil && facts.Connection.Problem != nil {
			return "Connection · " + problemLabel(facts.Connection.Problem)
		}
	}
	return f.Description
}

func (facts configFacts) writeConfigFindings(b *strings.Builder, findings []doctor.Finding, width int, verbose, group bool) {
	for _, f := range findings {
		if group && len(f.Evidence) > 0 && f.Evidence[0].Kind == string(collect.Policy) {
			continue // The policy has its own row under the selected connection.
		}
		tone := render.Warn
		if f.Severity == doctor.Error {
			tone = render.Bad
		}
		item := render.Item(tone, facts.findingLabel(f), width, "  ")
		if render.Width(item)+2+render.Width(f.RuleID) <= width {
			item += "  " + render.Faint(f.RuleID)
		} else {
			item += "\n    " + render.Faint(f.RuleID)
		}
		b.WriteString(item + "\n")
		if verbose && len(f.Evidence) > 0 {
			b.WriteString(render.Indent(render.Parts(width-4, f.Summary, f.Evidence[0].Field), "    ") + "\n")
		}
	}
}

func writeGaps(b *strings.Builder, missing []string, width int) {
	if len(missing) == 0 {
		return
	}
	labels := make([]string, len(missing))
	for index, reason := range missing {
		labels[index] = render.Humanize(reason)
	}
	b.WriteString(render.Wrap("Gaps · "+strings.Join(labels, ", "), width, "  ") + "\n")
}

func readiness(s configStatus) string {
	ready := "Ready=" + firstNonEmpty(string(s.Ready), "Unknown")
	if s.ReadyReason != "" {
		ready += " · " + s.ReadyReason
	}
	if s.Stalled == shared.ConditionTrue {
		ready += " · Stalled=True"
		if s.StalledGeneration == nil || s.Generation == nil || *s.StalledGeneration != *s.Generation {
			ready += " at generation " + numberOrUnknown(s.StalledGeneration)
		}
	}
	return ready
}

func readyLabel(s configStatus) string {
	ready := readiness(s)
	if s.Problem != nil {
		ready += " · " + problemLabel(s.Problem)
	}
	return ready
}

func modeLabel(s configStatus) string {
	if s.ModeSource == diagnose.ModeUnknown {
		return "unknown"
	}
	return string(s.Mode) + " · " + render.Humanize(string(s.ModeSource))
}

func configFields(f configFacts, verbose bool) []render.Field {
	var fields []render.Field
	add := func(label, value string) { fields = append(fields, render.Field{Label: label, Value: value}) }
	resource := func(label string, s configStatus) {
		ready := readiness(s)
		if !verbose {
			ready += " · generation " + numberOrUnknown(s.Generation)
		}
		add(label, ready)
	}
	if p := f.Policy; p != nil {
		resource("Policy", p.configStatus)
		add("Connection name", p.ConnectionName)
		add("Mode", modeLabel(p.configStatus))
		fields = append(fields, f.guardFields(verbose)...)
		add("Deletion", p.DeletionPolicy)
		add("OpenBao namespace", firstNonEmpty(p.OpenBaoNamespace, "(root)"))
		add("Policy path", p.Path)
		if f.Comparison == nil {
			add("Comparison", "not reported")
		} else {
			c := f.Comparison
			add("Reported action", string(c.Action)+" · mode "+string(c.EffectiveDriftPolicy))
			if len(c.DifferingFields) > 0 {
				add("Differing fields", strings.Join(c.DifferingFields, ", "))
			}
			if len(c.UnverifiedFields) > 0 {
				add("Unverified fields", strings.Join(c.UnverifiedFields, ", "))
			}
		}
	}
	if c := f.Connection; c != nil {
		resource("Connection", c.configStatus)
		if f.Policy != nil {
			add("Connection sync", syncDetail(c.configStatus))
		}
		if f.Policy == nil || verbose {
			add("Default mode", modeLabel(c.configStatus))
		}
		id := firstNonEmpty(c.ClusterID, "not reported")
		if c.ClusterID != "" && (c.Ready != shared.ConditionTrue || c.ReadyReason != "LoggedIn" ||
			c.Freshness != shared.FreshnessFresh || c.GenerationState != shared.GenerationCurrent ||
			c.ReadyGenerationState != shared.GenerationCurrent || c.Paused || c.Deleting) {
			id += " (last reported)"
		}
		add("OpenBao cluster ID", id)
	}
	if verbose {
		fields = append(fields, configIdentityFields(f)...)
		add("Maximum sync age", f.MaxAge)
		if f.Comparison != nil {
			add("Compared UID", f.Comparison.ConnectionUID)
			add("Compared generation", numberOrUnknown(f.Comparison.ConnectionGeneration))
			add("Compared cluster ID", f.Comparison.ClusterID)
		}
	}
	return append(fields, historyFields(f)...)
}

func historyFields(f configFacts) []render.Field {
	if f.Policy == nil {
		return nil
	}
	var fields []render.Field
	if start := f.Policy.ReadStartedAt; start != nil {
		fields = append(fields, render.Field{Label: "Read started", Value: start.UTC().Format(time.RFC3339)})
	}
	if w := f.Policy.LastWrite; w != nil {
		fields = append(
			fields,
			render.Field{
				Label: "Last acknowledged write",
				Value: fmt.Sprintf("%s · %s · policy generation %d", w.Action, w.AcknowledgedAt.UTC().Format(time.RFC3339), w.Generation),
			},
			render.Field{
				Label: "Historical connection",
				Value: fmt.Sprintf("UID %s · generation %d · cluster %s", w.ConnectionUID, w.ConnectionGeneration, w.ClusterID),
			},
			render.Field{Label: "Historical target", Value: firstNonEmpty(w.OpenBaoNamespace, "(root)") + " · " + w.Path},
		)
	}
	return fields
}

func configReason(reason string) string {
	switch reason {
	case "enforcement_not_requested":
		return "Observe cannot establish enforcement."
	case "no_write":
		return "The policy matched at the last reported sync."
	case "policy_denied", "connection_denied", "confirmation_denied", "policies_denied":
		return "Kubernetes denied the " + strings.TrimSuffix(reason, "_denied") + " read."
	case "policy_not_ready", "policy_conflict":
		return "The operator reports a policy failure."
	case "comparison_changed":
		return "The operator comparison changed between policy reads. A match needs a consistent sample."
	case "interrupted":
		return "Observation was interrupted."
	case "comparison_missing":
		return "No structured comparison was reported. Ready alone cannot verify a match."
	case "connection_name_mismatch":
		return "The selected connection differs from the policy reference."
	case "connection_uid_mismatch", "connection_replaced":
		return "The connection UID differs from the selected identity."
	case "connection_not_ready":
		return "The connection has no confirmed successful check."
	case "policy_changed", "generation_changed":
		return "The selected policy changed during observation."
	case "confirmation_replaced", "policy_replaced":
		return "A new policy has the selected name and a different UID."
	case "connection_generation_changed":
		return "The selected connection generation changed during observation."
	case "cluster_id_changed", "source_cluster_mismatch":
		return "The reported OpenBao cluster ID differs from the selected target."
	case "policy_sync_stale", "connection_sync_stale":
		return "The " + strings.TrimSuffix(reason, "_sync_stale") + " sync is older than --max-age."
	case "unverified_inputs":
		return "The operator cannot verify every policy input."
	default:
		return render.Humanize(reason)
	}
}
