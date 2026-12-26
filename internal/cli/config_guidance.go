package cli

import (
	"slices"
	"strings"
	"time"

	"github.com/kubebao/openbao-operator-client/diagnose"
	shared "github.com/kubebao/openbao-operator-client/evidence"

	"github.com/kubebao/openbao-operator-cli/internal/collect"
	"github.com/kubebao/openbao-operator-cli/internal/render"
)

func (f configFacts) syncSummary() string {
	label := "Policy"
	var s configStatus
	switch {
	case f.Policy != nil:
		s = f.Policy.configStatus
	case f.Connection != nil:
		label, s = "Connection", f.Connection.configStatus
	default:
		return ""
	}
	if s.LastSyncTime == nil {
		return label + " sync unknown"
	}
	return label + " sync " + s.LastSyncTime.UTC().Format(time.RFC3339) + " · " + syncDetail(s)
}

func syncDetail(s configStatus) string {
	age := syncAge(s)
	if s.LastSyncTime == nil {
		return "unknown"
	}
	if age == "unknown" {
		age = render.Humanize(string(s.Freshness))
	} else {
		age += " · " + string(s.Freshness)
	}
	return age
}

func (s configStatus) failed() bool {
	// Only the shared inspection establishes a current failure. A historical
	// Ready reason can survive a generation change.
	return slices.Contains(s.Attention, string(diagnose.RuleConfigConnection)) ||
		slices.Contains(s.Attention, string(diagnose.RuleConfigPolicy))
}

func (r configReport) decisionReason() string {
	if r.Verification != nil && r.Reason == "collected" {
		return r.Verification.Reason
	}
	return r.Reason
}

// A failed Ready condition names the operator report, never a guessed cause.
// Keep failed reads and changed selections ahead of facts from an earlier GET.
func (r configReport) failure() (string, *configStatus) {
	if r.drift() || r.held() {
		return "", nil
	}
	switch r.decisionReason() {
	case "collected", "threshold_reached", "policy_not_ready", "connection_not_ready", "policy_conflict",
		"policy_sync_unknown", "connection_sync_unknown", "policy_sync_stale", "connection_sync_stale", "comparison_missing":
	default:
		return "", nil
	}
	if r.Connection != nil && r.Connection.failed() {
		return "Connection", &r.Connection.configStatus
	}
	if r.Policy != nil && r.Policy.failed() {
		return "Policy", &r.Policy.configStatus
	}
	return "", nil
}

func (r configReport) restriction() string {
	switch r.decisionReason() {
	case "paused":
		return "Reconciliation paused"
	case "deleting":
		return "Deletion in progress"
	case "policy_conflict":
		return "Policy target conflict"
	}
	return ""
}

func (r configReport) drift() bool {
	if r.Verification != nil {
		return r.Verification.ResultCode == diagnose.Unmet
	}
	if r.ResultCode == string(diagnose.ConfigChanges) {
		return true
	}
	if r.Target.ConnectionName != "" || r.Policy == nil || r.Comparison == nil || len(r.MissingEvidence) != 0 ||
		r.Policy.Problem != nil ||
		r.Policy.Stalled == shared.ConditionTrue || r.Policy.Paused || r.Policy.Deleting {
		return false
	}
	return r.Policy.ReadyReason == "DriftDetected" || r.Policy.ReadyReason == "DriftAfterWrite"
}

func configNext(width int, text, command string) string {
	const indent = "  "
	return render.NextCommand(strings.TrimPrefix(render.Wrap(text, width, indent+"  "), indent+"  "), command, indent)
}

func (r configReport) next(width int) string {
	t := r.Target
	hint := func(text string) string { return render.Wrap(text, width, "  ") + "\n" }
	if advice := r.guardAdvice(width); advice != "" {
		return advice
	}
	if kind, failed := r.failure(); failed != nil {
		if failed.Problem != nil {
			return hint(problemGuidance(*failed.Problem))
		}
		resource := "openbaopolicies.config.kubebao.org"
		if kind == "Connection" {
			resource = "openbaoconnections.config.kubebao.org"
		}
		command := render.LocalCommand(t.Target, "kubectl", "-n", t.Namespace, "get", resource, failed.Name,
			"-o", `jsonpath={.status.conditions[?(@.type=="Ready")].message}`)
		return configNext(width, "Review the operator's Ready message locally with the resource owner", command)
	}
	switch r.decisionReason() {
	case "policy_not_found", "policy_deleted", "confirmation_deleted", "connection_deleted", "connection_not_found":
		kind := "policies"
		if strings.HasPrefix(r.decisionReason(), "connection_") {
			kind = "connections"
		}
		return configNext(width, "Check the namespace and list "+kind, render.ConfigCommand(t.Target, "list", kind, ""))
	case "policy_denied", "connection_denied", "confirmation_denied", "policies_denied":
		return hint("Check -n NAME and ask the Kubernetes administrator for the denied permission.")
	case "connection_name_mismatch":
		return hint("Compare --connection with spec.connectionRef.name. Confirm the intended target with the policy owner.")
	case "policy_replaced", "connection_replaced", "confirmation_replaced", "connection_uid_mismatch",
		"source_cluster_mismatch", "cluster_id_changed", "policy_changed", "generation_changed", "connection_generation_changed":
		return hint("Confirm the target identity and revision with the resource owner before starting a new check.")
	case "policy_sync_stale", "connection_sync_stale":
		return hint("Check operator reconciliation and wait for a new sync. Repeating the read does not trigger a sync.")
	case "policy_sync_inconsistent":
		return hint("Check operator and Kubernetes clocks and the order of the comparison and write timestamps.")
	case "mode_mismatch":
		return hint("Compare the requested mode with the applied policy and the intended Git revision.")
	case "policy_generation_unconfirmed", "connection_generation_unconfirmed", "comparison_changed":
		return hint("Check that the operator acknowledged the selected revision and published a consistent comparison.")
	case "paused", "deleting", "policy_conflict":
		return hint("Resolve the reported restriction with the resource owner before checking again.")
	}
	if r.drift() {
		if r.Comparison != nil && r.Comparison.EffectiveDriftPolicy == shared.Enforce {
			return hint(
				"A difference remained after a write. Check for other writers with the policy owner. Another write is not guaranteed.",
			)
		}
		advice := hint("Review Git history and identify other writers. Do not enable Enforce while another writer is active.")
		if t.ConnectionName == "" {
			advice += r.followUp(width)
		}
		return advice
	}
	if r.Policy != nil && (r.Policy.Paused || r.Policy.Deleting) ||
		r.Connection != nil && (r.Connection.Paused || r.Connection.Deleting) {
		return hint("Confirm the pause or deletion with the resource owner before checking again.")
	}
	if r.ExitCode == 3 || len(r.MissingEvidence) > 0 {
		return hint("Ask the operator administrator to check reconciliation and the installed CRDs for the missing evidence.")
	}
	return r.followUp(width)
}

func problemGuidance(p shared.ConfigProblem) string {
	if p.Source == "OpenBao" && p.Code == "Forbidden" {
		switch p.Stage {
		case "Compare":
			return "Ask the OpenBao administrator to check the operator's read access to the policy."
		case "Write":
			return "Review the intended writer and its permissions with the OpenBao administrator."
		case "Verify":
			return "Check the operator's read access with the OpenBao administrator. The write result is unverified."
		}
	}
	if p.Source == "Kubernetes" && p.Stage == "Resolve" {
		return "Check the referenced Kubernetes objects and the operator's access with the namespace owner."
	}
	return "Review the reported stage and code with the operator administrator before retrying."
}

func (r configReport) followUp(width int) string {
	t := r.Target
	var flags []string
	if r.MaxAge != "" && r.MaxAge != defaultMaxAge.String() {
		flags = []string{"--max-age", r.MaxAge}
	}
	if t.Kind == string(collect.Connection) {
		if r.Command == "config doctor" && r.Dependents == nil {
			return configNext(width, "Inspect dependents with a namespaced policy LIST",
				render.ConfigCommand(t.Target, "doctor", "connection/"+t.Name, "", append(flags, "--dependents")...))
		}
		return ""
	}
	if r.Policy == nil || r.Command == "config check" || t.ConnectionName != "" && r.Command != "config status" {
		return ""
	}
	connection := firstNonEmpty(t.ConnectionName, r.Policy.ConnectionName)
	if !shared.ValidConfigName(connection) {
		return ""
	}
	requirement := "match"
	if r.Policy.DriftPolicy == shared.Enforce {
		requirement = string(diagnose.RequireEstablished)
	}
	args := append([]string{"--require", requirement}, flags...)
	return configNext(width, "Verify this policy with the selected connection",
		render.ConfigCommand(t.Target, "check", "policy/"+t.Name, connection, args...))
}

func policyDifference(c *configComparison) string {
	if c == nil {
		return "The operator reports a policy difference."
	}
	difference := "The operator reports a policy difference."
	switch c.Action {
	case shared.PolicyCreate:
		difference = "The policy is missing in OpenBao."
	case shared.PolicyUpdate:
		difference = "The policy text differs."
	}
	if c.EffectiveDriftPolicy == shared.Observe {
		difference += " Observe does not correct drift. The comparison cannot identify the writer."
	}
	if c.EffectiveDriftPolicy == shared.Enforce {
		difference += " The operator observed drift after a write."
	}
	if c.Action == shared.PolicyUpdate {
		difference += " A text difference alone cannot establish a permission change."
	}
	return difference
}

func displayReason(reason string) string {
	if reason == "observe_drift" {
		return "policy difference"
	}
	return reason
}
