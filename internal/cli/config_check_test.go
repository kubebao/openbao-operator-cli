package cli

import (
	"net/http"
	"slices"
	"strings"
	"testing"
)

func runPolicyCheck(t *testing.T, code int, reads []configResponse, flags ...string) checkReport {
	t.Helper()
	args := []string{"check", "policy/app-read", "--connection", "handoff", "--require", "match", "-o", "json"}
	raw := runConfig(t, code, reads, append(args, flags...)...)
	if strings.Count(raw, "\n") != 1 || strings.Contains(raw, `"inventory"`) {
		t.Fatalf("check produced a stream or included an inventory: %s", raw)
	}
	r := decodeReport[checkReport](t, raw, "config check", code)
	if r.Requirement != "match" || r.Target.Name != "app-read" || r.Target.Namespace != "platform" ||
		r.Target.ConnectionName != "handoff" || r.Attempts < 1 || r.Selected.UID != r.Target.UID {
		t.Fatalf("lost check scope: %s", raw)
	}
	return r
}

func TestPolicyConfirmation(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, first, last, reason string
		code                      int
	}{
		{"pending", "postwrite", "postwrite", "comparison_missing", 3},
		{"first read pending", "postwrite", "confirmed", "comparison_missing", 3},
		{"no previous match", "confirmed", "postwrite", "comparison_missing", 3},
		{"fresh read", "confirmed", "confirmed", "no_write", 0},
		{"remote denial", "denied", "denied", "policy_not_ready", 3},
		{"changed generation", "confirmed", "denied", "policy_changed", 3},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := postWriteFixture(t)
			r := runPolicyCheck(t, tc.code, policyReads(f[tc.first], f["connection"], f[tc.last]))
			if r.Reason != tc.reason || r.Attempts != 1 || r.WaitResult != "" || r.Connection == nil ||
				r.Selected.ConnectionUID != r.Connection.UID || len(r.Collection) != 3 {
				t.Fatalf("wrong policy decision: %+v", r)
			}
			if tc.first == "denied" && (len(r.Findings) == 0 || r.Comparison != nil) {
				t.Fatal("lost the independent request failure or reused a prior comparison")
			}
		})
	}
}

func TestPolicyWaitForConfirmation(t *testing.T) {
	t.Parallel()
	f := postWriteFixture(t)
	first := policyReads(f["postwrite"], f["connection"], f["confirmed"])
	second := policyReads(f["confirmed"], f["connection"], f["confirmed"])
	r := runPolicyCheck(t, 0, slices.Concat(first, second), "--wait", "--poll-interval", "100ms", "--wait-timeout", "3s")
	if r.Attempts != 2 || r.WaitResult != "satisfied" || r.Reason != "no_write" ||
		r.Selected.Generation == nil || *r.Selected.Generation != 4 || r.Comparison == nil || r.Comparison.Action != "None" {
		t.Fatalf("did not confirm the same generation: %+v", r)
	}
}

func TestPolicyWaitForStableComparison(t *testing.T) {
	t.Parallel()
	current, earlier := loadConfigFixture(t, "compare"), loadConfigFixture(t, "compare")
	status := earlier.Policy["status"].(map[string]any)
	ready := status["conditions"].([]any)[0].(map[string]any)
	ready["status"], ready["reason"] = "False", "DriftDetected"
	status["comparison"].(map[string]any)["action"] = "Create"
	first := policyReads(earlier.Policy, current.Connection, current.Policy)
	r := runPolicyCheck(t, 3, first)
	if r.Reason != "comparison_changed" || len(r.Findings) != 1 || r.Findings[0].RuleID != "KBAO-CONFIG-003" {
		t.Fatalf("a changing report hid drift: %+v", r)
	}
	next := policyReads(current.Policy, current.Connection, current.Policy)
	r = runPolicyCheck(t, 0, slices.Concat(first, next), "--wait", "--poll-interval", "100ms")
	if r.Attempts != 2 || r.WaitResult != "satisfied" || len(r.Findings) != 0 {
		t.Fatalf("new sample inherited a stale finding: %+v", r)
	}
}

func TestPolicyWaitRejectsChangesAndDenials(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		reason string
		reads  int
	}{
		{"policy_replaced", 1},
		{"connection_replaced", 2},
		{"confirmation_replaced", 3},
		{"connection_denied", 2},
		{"confirmation_denied", 3},
		{"connection_name_mismatch", 1},
		{"generation_changed", 3},
		{"connection_generation_changed", 3},
		{"cluster_id_changed", 3},
	} {
		t.Run(tc.reason, func(t *testing.T) {
			t.Parallel()
			f := postWriteFixture(t)
			first := policyReads(f["postwrite"], f["connection"], f["postwrite"])
			next := postWriteFixture(t)
			policy, connection := next["confirmed"], next["connection"]
			last := postWriteFixture(t)["confirmed"]
			second := policyReads(policy, connection, last)
			switch tc.reason {
			case "policy_replaced":
				policy["metadata"].(map[string]any)["uid"] = "new-policy"
			case "connection_replaced":
				connection["metadata"].(map[string]any)["uid"] = "new-connection"
			case "confirmation_replaced":
				last["metadata"].(map[string]any)["uid"] = "new-policy"
			case "confirmation_denied", "connection_denied":
				second[tc.reads-1].body = http.StatusForbidden
			case "connection_name_mismatch":
				policy["spec"].(map[string]any)["connectionRef"].(map[string]any)["name"] = "other"
			case "generation_changed":
				for _, obj := range []map[string]any{policy, last} {
					setConfigGeneration(obj, 5)
				}
			case "connection_generation_changed":
				setConfigGeneration(connection, 2)
				for _, obj := range []map[string]any{policy, last} {
					obj["status"].(map[string]any)["comparison"].(map[string]any)["connectionGeneration"] = 2
				}
			case "cluster_id_changed":
				connection["status"].(map[string]any)["clusterID"] = "new-cluster"
				for _, obj := range []map[string]any{policy, last} {
					obj["status"].(map[string]any)["comparison"].(map[string]any)["clusterID"] = "new-cluster"
				}
			}
			r := runPolicyCheck(t, 3, slices.Concat(first, second[:tc.reads]), "--wait", "--poll-interval", "100ms")
			if r.Reason != tc.reason || r.WaitResult != "stopped" || r.Attempts != 2 || r.ResultCode != "incomplete" ||
				r.Selected.UID != f["postwrite"]["metadata"].(map[string]any)["uid"] ||
				r.Selected.ConnectionUID != f["connection"]["metadata"].(map[string]any)["uid"] ||
				r.Selected.Generation == nil || *r.Selected.Generation != 4 || r.Selected.ConnectionGeneration == nil ||
				*r.Selected.ConnectionGeneration != 1 || len(r.MissingEvidence) == 0 {
				t.Fatalf("wait lost the original selection or followed a replacement: %+v", r)
			}
		})
	}
}

func setConfigGeneration(obj map[string]any, generation int) {
	obj["metadata"].(map[string]any)["generation"] = generation
	status := obj["status"].(map[string]any)
	status["observedGeneration"] = generation
	status["conditions"].([]any)[0].(map[string]any)["observedGeneration"] = generation
}

func TestConfigWatchStopsAtConnectionReplacement(t *testing.T) {
	t.Parallel()
	f, replacement := loadConfigFixture(t, "compare"), loadConfigFixture(t, "compare")
	replacement.Connection["metadata"].(map[string]any)["uid"] = "new-connection"
	reads := append(
		policyReads(f.Policy, f.Connection, f.Policy),
		configResponse{policyGET, f.Policy},
		configResponse{connectionGET, replacement.Connection},
	)
	raw := runConfig(t, 3, reads, "status", "policy/app-read", "--connection", "handoff", "-w", "--poll-interval", "100ms", "-o", "json")
	lines := strings.Split(strings.TrimSpace(raw), "\n")
	if len(lines) != 2 {
		t.Fatalf("wanted two watch samples, got %s", raw)
	}
	first := decodeReport[configReport](t, lines[0], "config status", 0)
	last := decodeReport[configReport](t, lines[1], "config status", 3)
	if first.Verification == nil || first.Verification.ResultCode != "satisfied" || last.Connection != nil ||
		last.Target.ConnectionUID != first.Target.ConnectionUID || last.Reason != "connection_replaced" ||
		last.Verification == nil || last.Verification.ResultCode != "incomplete" {
		t.Fatalf("watch reused a successful result: %s", raw)
	}
}

func TestPolicyWaitTimeoutRetainsLastDecision(t *testing.T) {
	t.Parallel()
	pending := postWriteFixture(t)
	drift := loadConfigFixture(t, "drift")
	for _, tc := range []struct {
		name  string
		reads []configResponse
		code  int
		state string
	}{
		{"no comparison", policyReads(pending["postwrite"], pending["connection"], pending["postwrite"]), 3, "incomplete"},
		{"known drift", policyReads(drift.Policy, drift.Connection, drift.Policy), 2, "unmet"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			r := runPolicyCheck(t, tc.code, tc.reads, "--wait", "--wait-timeout", "500ms", "--poll-interval", "2s")
			if r.Attempts != 1 || r.WaitResult != "timeout" || r.ResultCode != tc.state || r.Selected.Generation == nil {
				t.Fatalf("lost last decision: %+v", r)
			}
		})
	}
}
