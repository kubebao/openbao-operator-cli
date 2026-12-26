package cli

import (
	"strings"
	"testing"

	"github.com/kubebao/openbao-operator-client/diagnose"
	shared "github.com/kubebao/openbao-operator-client/evidence"

	"github.com/kubebao/openbao-operator-cli/internal/doctor"
)

func TestFirstReadFindingKeepsItsOwnProblem(t *testing.T) {
	t.Parallel()
	facts := configFacts{Policy: &policyStatus{configStatus: configStatus{
		Problem: &shared.ConfigProblem{Source: "Kubernetes", Stage: "Resolve", Code: "Forbidden"},
	}}}
	findings := []doctor.Finding{
		{RuleID: string(diagnose.RuleConfigPolicy)},
		{
			RuleID:      string(diagnose.RuleConfigPolicy),
			Subsubject:  "first-read",
			Description: "The first policy read reported OpenBao / Verify / Forbidden.",
		},
	}
	var out strings.Builder
	facts.writeConfigFindings(&out, findings, 48, false, false)
	text := strings.Join(strings.Fields(out.String()), " ")
	if strings.Count(text, "Kubernetes/Resolve/Forbidden") != 1 || !strings.Contains(text, findings[1].Description) {
		t.Fatalf("the confirmation obscured the first read: %s", text)
	}
}
