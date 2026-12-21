package cli

import (
	"bytes"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/kubebao/openbao-operator-client/operations"

	"github.com/kubebao/openbao-operator-cli/internal/control"
)

func TestRestartRestrictionsDoNotSubmit(t *testing.T) {
	t.Parallel()
	for _, blocker := range []operations.RestartBlocker{
		operations.RestartPaused, operations.RestartOperationLock, operations.RestartRestoreHold,
		operations.RestartBreakGlass, operations.RestartBreakGlassUnknown, operations.RestartRequestedStrategy,
		operations.RestartEffectiveStrategy, operations.RestartStrategyUnknown, operations.RestartGenerationUnconfirmed,
	} {
		t.Run(string(blocker), func(t *testing.T) {
			cluster := (&restartFixture{group: "openbao.org", generation: 2}).cluster()
			metadata := cluster["metadata"].(map[string]any)
			status, spec := cluster["status"].(map[string]any), cluster["spec"].(map[string]any)
			switch blocker {
			case operations.RestartPaused:
				spec["paused"] = true
			case operations.RestartOperationLock:
				status["operationLock"] = map[string]any{"operation": "Restore"}
			case operations.RestartRestoreHold:
				metadata["annotations"] = map[string]any{"openbao.org/restore-hold": "restore-1"}
			case operations.RestartBreakGlass:
				status["breakGlass"] = map[string]any{"active": true}
			case operations.RestartBreakGlassUnknown:
				status["breakGlass"] = map[string]any{}
			case operations.RestartRequestedStrategy:
				spec["upgrade"] = map[string]any{"strategy": "BlueGreen"}
			case operations.RestartEffectiveStrategy:
				status["acceptedUpgradeStrategy"] = "BlueGreen"
			case operations.RestartStrategyUnknown:
				delete(spec, "upgrade")
			case operations.RestartGenerationUnconfirmed:
				status["observedGeneration"] = 1
			}
			server := statusServer(t, "context-namespace", func(w http.ResponseWriter, _ *http.Request) { restartJSON(t, w, cluster) })
			cfg := statusConfig(t, server.URL)
			run := func(verb string, code int, flags ...string) string {
				t.Helper()
				var stdout, stderr bytes.Buffer
				args := []string{"cluster", verb, "prod", "--api-group", "openbao.org", "--kubeconfig", cfg}
				if got := execute(t.Context(), "kubectl-kubebao", append(args, flags...), &stdout, &stderr); got != code {
					t.Fatalf("exit %d: %s %s", got, &stdout, &stderr)
				}
				return stdout.String()
			}
			raw := run("restart", 3, "-o", "json")
			report := decodeReport[struct {
				control.RestartReport
				resultInfo
			}](t, raw, "cluster restart", 3)
			if report.Submission != nil || report.Plan != nil || !slices.Contains(report.Blockers, blocker) ||
				report.ResultCode != "restart_blocked" || report.Reason != string(blocker) || report.Strategy == nil {
				t.Fatalf("blocked restart was not explained: %s", raw)
			}
			output := squeezeText(run("restart", 3, "--dry-run"))
			if !strings.Contains(output, blocker.Summary()) || !strings.Contains(output,
				"kubectl kubebao cluster status prod -n context-namespace --api-group openbao.org") ||
				strings.Contains(output, "kubectl kubebao cluster restart") {
				t.Fatalf("unsafe or missing restart guidance: %s", output)
			}
			if blocker == operations.RestartStrategyUnknown {
				for _, text := range []string{output, squeezeText(run("status", 0, "-v"))} {
					if !strings.Contains(text, "Requested strategy not reported") ||
						!strings.Contains(text, "Accepted strategy RollingUpdate") {
						t.Fatalf("absent strategy inferred from accepted default: %s", text)
					}
				}
			}
		})
	}
}

func TestAcceptedRestartAwaitingGenerationAcknowledgement(t *testing.T) {
	t.Parallel()
	for _, format := range []string{"text", "json"} {
		t.Run(format, func(t *testing.T) {
			t.Parallel()
			f := &restartFixture{workload: "generation-lag"}
			server := f.serve(t)
			args := []string{
				"cluster", "restart", "prod", "--api-group", f.group,
				"--kubeconfig", statusConfig(t, server.URL), "--wait", "--wait-timeout", "1s", "--poll-interval", "5s", "-o", format,
			}
			var out, stderr bytes.Buffer
			if code := Execute(t.Context(), args, &out, &stderr); code != 3 || f.patches.Load() != 1 {
				t.Fatalf("wanted one submission and an incomplete wait: %d %s %s", code, &out, &stderr)
			}
			if format == "text" {
				text := squeezeText(out.String())
				if !strings.Contains(text, "accepted by the API server") || !strings.Contains(text, "current cluster generation") ||
					strings.Contains(text, "restriction blocks") || strings.Contains(text, "Restart not submitted") {
					t.Fatalf("missing acknowledgement misreported as a restriction: %s", text)
				}
				return
			}
			report := decodeReport[struct {
				control.RestartReport
				resultInfo
			}](t, out.String(), "cluster restart", 3)
			want := []operations.AssessmentReason{operations.ReasonGeneration, operations.ReasonRestartBlocked}
			if report.Submission == nil || report.Submission.Outcome != operations.OutcomeAccepted ||
				report.ResultCode != "wait_incomplete" || report.Assessment == nil ||
				report.Assessment.State != operations.AssessmentInsufficient || !slices.Equal(report.Assessment.Reasons, want) ||
				report.Reason != string(operations.ReasonGeneration) || len(report.Blockers) != 0 {
				t.Fatalf("missing acknowledgement obscured or changed evidence: %s", &out)
			}
		})
	}
}
