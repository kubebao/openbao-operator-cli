package cli

import (
	"fmt"
	"strings"
	"time"

	"github.com/kubebao/openbao-operator-client/diagnose"
	shared "github.com/kubebao/openbao-operator-client/evidence"

	"github.com/kubebao/openbao-operator-cli/internal/render"
)

// Keep the reported decision separate from the result of verifying both reads.
// Only approved decision fields belong in CLI output.
type enforcementReport struct {
	*DecisionBinding
	State                shared.EnforcementState  `json:"state"`
	Reason               shared.EnforcementReason `json:"reason"`
	InitialSyncPolicy    shared.InitialSyncPolicy `json:"initialSyncPolicy,omitempty"`
	ThroughGeneration    int64                    `json:"throughGeneration,omitempty"`
	ActivationGeneration int64                    `json:"activationGeneration,omitempty"`
	EstablishedAt        *time.Time               `json:"establishedAt,omitempty"`
	ReviewStartedAt      *time.Time               `json:"reviewStartedAt,omitempty"`
	ReviewAction         shared.PolicyAction      `json:"reviewAction,omitempty"`
}

// DecisionBinding identifies the target recorded by the operator.
type DecisionBinding struct {
	PolicyUID            string `json:"policyUID"`
	ConnectionName       string `json:"connectionName"`
	ConnectionKind       string `json:"connectionKind"`
	ConnectionNamespace  string `json:"connectionNamespace"`
	ConnectionUID        string `json:"connectionUID"`
	ConnectionGeneration int64  `json:"connectionGeneration"`
	ClusterID            string `json:"clusterID"`
	OpenBaoNamespace     string `json:"openBaoNamespace"`
	Path                 string `json:"path"`
}

func projectEnforcement(e *shared.PolicyEnforcement) *enforcementReport {
	if e == nil {
		return nil
	}
	report := &enforcementReport{
		State: e.State, Reason: e.Reason, InitialSyncPolicy: e.InitialSyncPolicy,
		ThroughGeneration: e.ThroughGeneration, ActivationGeneration: e.ActivationGeneration,
		EstablishedAt: e.EstablishedAt.Value, ReviewStartedAt: e.ReviewStartedAt.Value, ReviewAction: e.ReviewAction,
	}
	// Invalid historical fields can leave just a bounded hold and its reason.
	if e.ValidBinding() {
		report.DecisionBinding = &DecisionBinding{
			PolicyUID: e.PolicyUID, ConnectionName: e.ConnectionName, ConnectionKind: e.ConnectionKind,
			ConnectionNamespace: e.ConnectionNamespace, ConnectionUID: e.ConnectionUID, ConnectionGeneration: e.ConnectionGeneration,
			ClusterID: e.ClusterID, OpenBaoNamespace: e.OpenBaoNamespace, Path: e.Path,
		}
	}
	return report
}

func (r checkReport) policyCheck() bool {
	return r.Requirement == diagnose.RequireMatch || r.Requirement == diagnose.RequireEstablished
}

func (f configFacts) held() bool {
	return f.Policy != nil && f.Policy.Enforcement != nil && f.Policy.Enforcement.State == shared.EnforcementHeld
}

func (f configFacts) guardFields(verbose bool) []render.Field {
	p := f.Policy
	if p == nil {
		return nil
	}
	var fields []render.Field
	add := func(label, value string) { fields = append(fields, render.Field{Label: label, Value: value}) }
	if verbose || p.DriftPolicy != shared.Observe || p.InitialSyncPolicy != "" {
		add("Initial sync policy", firstNonEmpty(string(p.InitialSyncPolicy), "not selected"))
	}
	e := p.Enforcement
	if e == nil {
		add("Reported decision", "unavailable")
	} else {
		if verbose && e.DecisionBinding != nil {
			add("Decision policy UID", e.PolicyUID)
			add("Decision connection", e.ConnectionKind+" · "+e.ConnectionNamespace+"/"+e.ConnectionName)
			add("Decision binding", fmt.Sprintf("UID %s · generation %d", e.ConnectionUID, e.ConnectionGeneration))
			add("Decision cluster ID", e.ClusterID)
			add("Decision target", firstNonEmpty(e.OpenBaoNamespace, "(root)")+" · "+e.Path)
		}
		if !f.held() {
			add("Reported decision", string(e.State)+" · "+string(e.Reason))
		}
		if e.DecisionBinding != nil && e.InitialSyncPolicy != p.InitialSyncPolicy {
			add("Recorded choice", firstNonEmpty(string(e.InitialSyncPolicy), "not selected"))
		}
		if e.ThroughGeneration > 0 && (verbose || p.Generation == nil || e.ThroughGeneration != *p.Generation) {
			add("Decision through", fmt.Sprintf("generation %d", e.ThroughGeneration))
		}
		if e.ReviewStartedAt != nil {
			add("Review started", e.ReviewStartedAt.UTC().Format(time.RFC3339)+" · "+string(e.ReviewAction))
		}
		if e.EstablishedAt != nil {
			add(
				"Recorded activation",
				fmt.Sprintf("generation %d · %s", e.ActivationGeneration, e.EstablishedAt.UTC().Format(time.RFC3339)),
			)
		}
	}
	if f.FirstHoldReason != "" {
		add("First read hold", string(f.FirstHoldReason))
	}
	return fields
}

func (f configFacts) guardSummary(width int) string {
	if f.Policy == nil {
		return ""
	}
	var text string
	switch {
	case f.held():
		text = "Enforcement held · " + string(f.Policy.Enforcement.Reason) + ". Review required."
	case f.FirstHoldReason != "":
		text = "The first read reported a hold. Enforcement not verified."
	case f.Established != nil && *f.Established:
		text = "Enforcement verified for the selected binding."
	case f.Policy.DriftPolicy == shared.Observe:
		text = "Observe does not authorize policy writes."
	case f.Established == nil:
		text = "Enforcement not checked."
	default:
		text = "Enforcement not verified."
	}
	return render.Wrap(text, width, "  ") + "\n"
}

func holdGuidance(reason shared.EnforcementReason) string {
	switch reason {
	case "TargetMissing":
		return "The operator reported a missing target. No recreation is pending. " +
			"Review audit history, affected roles and access before restoring or retiring the policy."
	case "TargetExpiring":
		return "Preserve the expiry. Review the deadline and affected roles with the owner in Observe. Do not restore an expired grant."
	case "TargetOccupied":
		return "Review the existing policy and its owner in Observe. Equal content does not authorize taking ownership."
	case "Interrupted", "WriteFailed", "VerificationFailed":
		return "Check audit history and the target before a new review in Observe. A later match cannot identify the writer."
	case "BindingChanged":
		return "Confirm the connection UID, generation, cluster, namespace and path with the owner. Start a new review in Observe."
	case "ReviewExpired", "ReviewRequired":
		return "Obtain a fresh review in Observe after writer retirement. Increasing --max-age cannot extend the review window."
	case "UnsupportedResponse":
		return "Check the target and operator compatibility with the administrator. Keep writes disabled during review."
	default:
		return "Review the applied generation, binding and remote revision in Observe. A later match cannot release this hold."
	}
}

func (r configReport) guardAdvice(width int) string {
	hint := func(text string) string { return render.Wrap(text, width, "  ") + "\n" }
	if r.held() {
		advice := hint(holdGuidance(r.Policy.Enforcement.Reason))
		if strings.HasSuffix(r.Reason, "_denied") {
			advice += hint("Ask the Kubernetes administrator for the denied permission.")
		}
		if r.Policy.Problem != nil {
			advice += hint(problemGuidance(*r.Policy.Problem))
		}
		return advice
	}
	if r.FirstHoldReason != "" {
		return hint(holdGuidance(r.FirstHoldReason))
	}
	reason := r.decisionReason()
	switch reason {
	case "mode_unconfirmed", "initial_sync_policy_missing", "retention_unconfirmed":
		return hint("Review the applied policy in Git. Declare its mode and Retain. Enforce requires an initial sync policy.")
	case "enforcement_not_requested":
		return hint("The applied policy is in Observe. Check the intended mode and writer handoff with the owner.")
	case "enforcement_pending", "enforcement_checking":
		if r.Policy != nil && r.Policy.Problem != nil {
			return hint(problemGuidance(*r.Policy.Problem))
		}
		return hint("Check the operator's progress and current review. Do not assume a write occurred.")
	case "enforcement_held":
		return hint("Review both policy observations and audit history with the owner. A later match cannot release a hold.")
	}
	if strings.HasPrefix(reason, "enforcement_") {
		return hint("Verify the installed schema and controller, the selected binding and the current policy decision before activation.")
	}
	return ""
}
