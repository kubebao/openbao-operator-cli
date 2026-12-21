package cli

import (
	"fmt"
	"strings"

	"github.com/kubebao/openbao-operator-client/diagnose"
	shared "github.com/kubebao/openbao-operator-client/evidence"

	"github.com/kubebao/openbao-operator-cli/internal/collect"
	"github.com/kubebao/openbao-operator-cli/internal/doctor"
	"github.com/kubebao/openbao-operator-cli/internal/render"
)

func writeConfigInspection(out *render.Output, display displayOptions, r configReport) error {
	var err error
	if display.output == "json" {
		err = writeJSON(out.Unstyled(), r)
	} else {
		_, err = out.WriteString(r.text(out.Width(), display.verbose))
	}
	if err != nil {
		return err
	}
	return reportResult("config", r.Reason, r.ExitCode)
}

func (r configReport) text(width int, verbose bool) string {
	var b strings.Builder
	b.WriteString(render.TargetHeading(r.Target.Kind, r.Target.Target) + "\n\n")
	b.WriteString(r.headline() + "\n")
	if r.Verification != nil {
		if r.Verification.ResultCode == diagnose.Unmet {
			b.WriteString(render.Wrap(policyDifference(r.Comparison), width, "  ") + "\n")
		} else if r.Verification.ResultCode == diagnose.Incomplete && r.Reason != r.Verification.Reason {
			b.WriteString(render.Wrap("Policy match · "+configReason(r.Verification.Reason), width, "  ") + "\n")
		}
	} else if r.Policy != nil && r.Target.ConnectionName == "" {
		if r.Policy.ReadyReason == "DriftDetected" && r.Comparison != nil && len(r.Policy.MissingEvidence) == 0 {
			b.WriteString(render.Wrap("Operator report · "+policyDifference(r.Comparison), width, "  ") + "\n")
		}
		b.WriteString("  Connection not checked. This view uses the policy report only.\n")
	}
	if r.Connection != nil && r.Connection.Ready == shared.ConditionFalse {
		b.WriteString(
			render.Wrap(
				"The connection check failed. This report cannot distinguish a login failure from a failed health read.",
				width,
				"  ",
			) + "\n",
		)
	}
	writeGaps(&b, r.MissingEvidence, width)
	writeConfigFindings(&b, r.Findings, width, verbose, r.Dependents != nil)
	b.WriteString("\n" + render.Fields(configFields(r.configFacts, verbose), "  "))
	b.WriteString(render.CollectionTable(r.Collection, verbose, "  "))
	b.WriteString("\n" + configNext(r.Target, r.configFacts, r.Command, r.Dependents != nil))
	if r.Dependents != nil {
		b.WriteString(r.Dependents.text())
	}
	if verbose {
		b.WriteString(
			render.Wrap(
				"These Kubernetes reports describe applied resources. They cannot establish Git delivery or workload access.",
				width,
				"  ",
			) + "\n",
		)
	}
	return b.String()
}

func (r configReport) headline() string {
	switch r.ExitCode {
	case 1:
		return render.Status(render.Bad, "Target unavailable · "+configReason(r.Reason))
	case 3:
		return render.Status(render.Unknown, "Incomplete · "+configReason(r.Reason))
	case 2:
		return render.Status(render.Warn, "Findings reached the "+r.FailureThreshold+" threshold")
	}
	if r.Verification != nil {
		switch r.Verification.ResultCode {
		case diagnose.Satisfied:
			return render.Status(render.Good, "Applied policy matches the selected target")
		case diagnose.Unmet:
			return render.Status(render.Warn, "The operator reports a policy difference")
		default:
			return render.Status(render.Unknown, "Policy match unconfirmed")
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
	case s.Ready == shared.ConditionFalse:
		return render.Status(render.Bad, "Operator reports Ready=False · "+firstNonEmpty(s.ReadyReason, "reason unknown"))
	case len(r.MissingEvidence) > 0:
		return render.Status(render.Unknown, "Reported state needs review")
	case s.Ready == shared.ConditionTrue:
		return render.Status(render.Good, "Operator reports Ready=True · "+firstNonEmpty(s.ReadyReason, "reason unknown"))
	default:
		return render.Status(render.Unknown, "Readiness unknown")
	}
}

func (d configDependents) text() string {
	var b strings.Builder
	b.WriteString("\n" + render.Heading("Policies in this namespace") + "\n")
	if !d.Complete {
		b.WriteString("  Coverage incomplete · " + render.Humanize(d.Reason) + "\n")
	} else if len(d.Confirmed)+len(d.Unverified) == 0 {
		b.WriteString("  No policies reference the selected connection.\n")
	}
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
			if len(policy.Attention) > 0 {
				detail += " · " + strings.Join(policy.Attention, ", ")
			}
			b.WriteString("    " + policy.Name + " · " + detail + "\n")
		}
	}
	return b.String()
}

func writeConfigFindings(b *strings.Builder, findings []doctor.Finding, width int, verbose, group bool) {
	for _, f := range findings {
		if group && len(f.Evidence) > 0 && f.Evidence[0].Kind == string(collect.Policy) {
			continue // The policy has its own row under the selected connection.
		}
		tone := render.Warn
		if f.Severity == doctor.Error {
			tone = render.Bad
		}
		b.WriteString(render.Item(tone, f.Description+"  "+render.Faint(f.RuleID), width, "  ") + "\n")
		if verbose && len(f.Evidence) > 0 {
			b.WriteString("    " + f.Summary + " · " + f.Evidence[0].Field + "\n")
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

func readyLabel(s configStatus) string {
	ready := "Ready=" + firstNonEmpty(string(s.Ready), "Unknown")
	if s.ReadyReason != "" {
		ready += " · " + s.ReadyReason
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
		add(label, readyLabel(s)+" · generation "+numberOrUnknown(s.Generation))
		age := syncAge(s, *f.ReferenceTime)
		if age != "unknown" {
			age += " · " + string(s.Freshness)
		} else if s.LastSyncTime != nil {
			age = render.Humanize(string(s.Freshness))
		}
		add(label+" sync", age)
	}
	if p := f.Policy; p != nil {
		resource("Policy", p.configStatus)
		add("Connection name", p.ConnectionName)
		add("Mode", modeLabel(p.configStatus))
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
	return fields
}

func configNext(t reportTarget, f configFacts, command string, dependents bool) string {
	verb, prefix, connection := "doctor", "policy/", t.ConnectionName
	label := "Diagnose this policy"
	var args []string
	switch {
	case t.Kind == string(collect.Connection):
		prefix, label = "connection/", "Diagnose this connection"
		if command == "config doctor" && !dependents && f.Connection != nil {
			args, label = []string{"--dependents"}, "Inspect dependents with a namespaced policy LIST"
		} else if command == "config doctor" {
			verb, label = "status", "Inspect this connection"
		}
	case connection != "" && f.Policy != nil && f.Policy.ConnectionName != connection:
		verb, connection, label = "status", "", "Check the declared connection on this policy"
	case connection == "" && f.Policy != nil && shared.ValidConfigName(f.Policy.ConnectionName):
		verb, connection, label = "check", f.Policy.ConnectionName, "Verify this policy with the declared connection"
		args = []string{"--require", "match"}
	case command == "config doctor":
		verb, label = "status", "Inspect this policy"
	case command == "config status" && connection != "" && f.Policy != nil:
		verb, label, args = "check", "Check this applied policy", []string{"--require", "match"}
	}
	if f.MaxAge != "" && f.MaxAge != defaultMaxAge.String() {
		args = append(args, "--max-age", f.MaxAge)
	}
	return render.NextCommand(label, render.ConfigCommand(t.Target, verb, prefix+t.Name, connection, args...), "  ")
}

func policyDifference(c *configComparison) string {
	if c != nil {
		switch c.Action {
		case shared.PolicyCreate:
			return "The policy is missing in OpenBao. Enforce would create it."
		case shared.PolicyUpdate:
			return "The policy text differs. Enforce would update it. A text difference alone does not establish a permission change."
		}
	}
	return "The operator reports a policy difference."
}

func configReason(reason string) string {
	switch reason {
	case "no_write":
		return "The operator reports no write for the applied policy."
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
