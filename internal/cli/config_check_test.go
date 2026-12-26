package cli

import (
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"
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
	decisionFixture(earlier.Policy, current.Connection)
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

func TestPolicyDecisionTime(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name   string
		offset time.Duration
		code   int
		age    bool
	}{
		{"fresh", -4 * time.Minute, 0, true},
		{"stale", -31 * time.Minute, 3, true},
		{"future", time.Hour, 3, false},
		{"absent", 0, 3, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := loadConfigFixture(t, "compare")
			status := f.Policy["status"].(map[string]any)
			sync := time.Now().UTC().Add(tc.offset).Truncate(time.Second)
			status["lastSyncTime"] = sync.Format(time.RFC3339)
			if tc.offset == 0 {
				delete(status, "lastSyncTime")
			}
			reads := policyReads(f.Policy, f.Connection, f.Policy)
			r := runPolicyCheck(t, tc.code, reads)
			age := r.Policy.LastSyncAgeSeconds
			if (age != nil) != tc.age || tc.age && *age != int64(r.ReferenceTime.Sub(sync)/time.Second) ||
				r.Connection.LastSyncAgeSeconds == nil {
				t.Fatalf("age mismatch for %s: %+v", tc.name, r.Policy)
			}
			text := runConfig(t, tc.code, reads, "check", "policy/app-read", "--require", "match", "--connection", "handoff")
			if !strings.Contains(text, "application access") || strings.Contains(text, "config doctor") ||
				tc.age && !strings.Contains(strings.Split(text, "\n")[2], sync.Format(time.RFC3339)) ||
				!tc.age && strings.Contains(text, "Satisfied") {
				t.Fatal(text)
			}
		})
	}
}

func TestPolicyGuidanceAcrossCommands(t *testing.T) {
	t.Parallel()
	f := loadConfigFixture(t, "drift")
	denied := postWriteFixture(t)
	delete(denied["denied"]["status"].(map[string]any), "lastSyncTime")
	for _, verb := range []string{"status", "doctor", "check"} {
		args := []string{verb, "policy/app-read", "--connection", "handoff"}
		failedTitle := "Policy blocked"
		if verb == "check" {
			args = append(args, "--require", "match")
			failedTitle = "Incomplete · match"
		}
		for _, tc := range []struct {
			name  string
			reads []configResponse
			code  int
			want  string
		}{
			{"drift", policyReads(f.Policy, f.Connection, f.Policy), 2, "Observe does not correct drift"},
			{"failed request", policyReads(denied["denied"], denied["connection"], denied["denied"]), 3, "RequestFailed"},
			{"denied", []configResponse{{policyGET, http.StatusForbidden}}, 3, "Kubernetes denied"},
			{"absent", []configResponse{{policyGET, http.StatusNotFound}}, 1, "kubectl kubebao config list policies -n platform"},
		} {
			t.Run(verb+"/"+tc.name, func(t *testing.T) {
				code := tc.code
				if verb == "status" && len(tc.reads) == 3 {
					code = 0
				}
				text := squeezeText(runConfig(t, code, tc.reads, args...))
				if !strings.Contains(text, tc.want) || strings.Contains(text, "config doctor") || strings.Contains(text, "config status") ||
					strings.Contains(text, "Enforce would") || strings.Contains(text, "write_pending") || strings.Contains(text, "✓") {
					t.Fatal(text)
				}
				if tc.name == "failed request" && (!strings.Contains(text, failedTitle) ||
					!strings.Contains(text, "get openbaopolicies.config.kubebao.org app-read")) {
					t.Fatal(text)
				}
				if tc.name == "drift" && !strings.Contains(text, "another writer") {
					t.Fatal(text)
				}
			})
		}
	}
}

func TestPausedPolicyCheckIsIncomplete(t *testing.T) {
	t.Parallel()
	f := loadConfigFixture(t, "paused")
	reads := policyReads(f.Policy, f.Connection, f.Policy)
	r := runPolicyCheck(t, 3, reads)
	if r.ResultCode != "incomplete" || r.Reason != "paused" {
		t.Fatalf("unexpected paused result: %s (%s)", r.ResultCode, r.Reason)
	}
	text := runConfig(t, 3, reads, "check", "policy/app-read", "--connection", "handoff", "--require", "match")
	if !strings.Contains(text, "Incomplete · match") || !strings.Contains(text, "Reconciliation paused") {
		t.Fatal(text)
	}
}

func TestPolicyProblemAndHistoricalReceipt(t *testing.T) {
	t.Parallel()
	for _, stage := range []string{"Compare", "Write", "Verify"} {
		t.Run(stage, func(t *testing.T) {
			f := loadConfigFixture(t, "enforce")
			status := f.Policy["status"].(map[string]any)
			delete(status, "comparison")
			delete(status, "lastSyncTime")
			ready := status["conditions"].([]any)[0].(map[string]any)
			ready["status"] = "False"
			ready["reason"] = map[string]string{
				"Compare": "InitialComparisonFailed", "Write": "RequestFailed", "Verify": "VerificationFailed",
			}[stage]
			status["problem"] = map[string]any{"source": "OpenBao", "stage": stage, "code": "Forbidden"}
			if stage == "Verify" {
				status["lastWrite"] = map[string]any{
					"action": "Update", "generation": 1, "connectionUID": "previous", "connectionGeneration": 2,
					"clusterID": "original", "openBaoNamespace": "", "path": "sys/policies/acl/app-read",
					"acknowledgedAt": time.Now().UTC().Add(-time.Hour).Format(time.RFC3339),
				}
			}
			reads := policyReads(f.Policy, f.Connection, f.Policy)
			r := runPolicyCheck(t, 3, reads, "--wait")
			if r.ResultCode != "incomplete" || r.Reason != "policy_not_ready" ||
				r.Policy.Problem == nil || string(r.Policy.Problem.Stage) != stage ||
				(r.Policy.LastWrite != nil) != (stage == "Verify") || r.Comparison != nil || r.WaitResult != "stopped" {
				t.Fatalf("lost current failure or inferred a comparison: %+v", r)
			}
			text := runConfig(t, 3, reads, "check", "policy/app-read", "--connection", "handoff", "--require", "match")
			if !strings.Contains(text, "Incomplete · match") || strings.Count(text, "OpenBao/"+stage+"/Forbidden") != 1 ||
				strings.Contains(text, "Kubernetes denied") ||
				(stage == "Verify") != strings.Contains(text, "UID previous") {
				t.Fatal(text)
			}
		})
	}
}

func TestPolicyDifferenceWireReasons(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ mode, reason, expected string }{
		{"Observe", "DriftDetected", "write_pending"},
		{"Enforce", "DriftAfterWrite", "drift_after_write"},
	} {
		f := loadConfigFixture(t, "drift")
		f.Policy["spec"].(map[string]any)["driftPolicy"] = tc.mode
		status := f.Policy["status"].(map[string]any)
		status["conditions"].([]any)[0].(map[string]any)["reason"] = tc.reason
		status["comparison"].(map[string]any)["effectiveDriftPolicy"] = tc.mode
		if tc.mode == "Enforce" {
			decisionFixture(f.Policy, f.Connection)
		}
		reads := policyReads(f.Policy, f.Connection, f.Policy)
		check := runPolicyCheck(t, 2, reads)
		if check.Reason != tc.expected || check.ResultCode != "unmet" {
			t.Fatal(check.Reason)
		}
		for _, verb := range []string{"status", "doctor"} {
			code := 0
			if verb == "doctor" {
				code = 2
			}
			raw := runConfig(t, code, reads, verb, "policy/app-read", "--connection", "handoff", "-o", "json")
			r := decodeReport[configReport](t, raw, "config "+verb, code)
			if r.Verification == nil || r.Verification.Reason != tc.expected || r.Verification.ResultCode != "unmet" {
				t.Fatal(raw)
			}
			text := squeezeText(runConfig(t, code, reads, verb, "policy/app-read", "--connection", "handoff"))
			if !strings.Contains(text, "Policy difference") || strings.Contains(text, "blocked") ||
				(tc.mode == "Enforce") != strings.Contains(strings.Join(strings.Fields(text), " "), "Another write is not guaranteed") {
				t.Fatal(text)
			}
		}
	}
}

func TestPinnedPolicyDeletionStopsWait(t *testing.T) {
	t.Parallel()
	f := postWriteFixture(t)
	first := policyReads(f["postwrite"], f["connection"], f["postwrite"])
	r := runPolicyCheck(t, 3, append(first, configResponse{policyGET, http.StatusNotFound}), "--wait", "--poll-interval", "100ms")
	if r.Reason != "policy_deleted" || r.ResultCode != "incomplete" || r.Attempts != 2 || r.WaitResult != "stopped" ||
		r.Selected.UID == "" {
		t.Fatalf("lost pinned selection on deletion: %+v", r)
	}
}

func TestStalledPolicyCannotShowSuccess(t *testing.T) {
	t.Parallel()
	f := loadConfigFixture(t, "compare")
	status := f.Policy["status"].(map[string]any)
	status["conditions"] = append(status["conditions"].([]any), map[string]any{
		"type": "Stalled", "status": "True", "observedGeneration": 1, "reason": "RequestFailed",
	})
	reads := policyReads(f.Policy, f.Connection, f.Policy)
	check := runPolicyCheck(t, 3, reads, "--wait")
	if check.Reason != "policy_not_ready" || check.WaitResult != "stopped" {
		t.Fatal(check.Reason)
	}
	text := runConfig(t, 0, []configResponse{{policyGET, f.Policy}}, "status", "policy/app-read")
	if strings.Contains(text, "✓") || !strings.Contains(text, "Stalled=True") {
		t.Fatal(text)
	}
}

func TestObserveWatchRemembersOnlyVerifiedSameGenerationMatch(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name                            string
		same, gap, older, rebound, want bool
	}{
		{name: "earlier match", same: true, want: true},
		{name: "new generation"},
		{name: "incomplete sample", same: true, gap: true},
		{name: "older sync", same: true, older: true},
		{name: "new connection generation", same: true, rebound: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			match, drift := loadConfigFixture(t, "compare"), loadConfigFixture(t, "drift")
			p := match.Policy
			s := p["status"].(map[string]any)
			when := time.Now().UTC().Add(-2 * time.Minute)
			if tc.older {
				when = time.Now().UTC().Add(-10 * time.Second)
			}
			s["lastSyncTime"] = when.Format(time.RFC3339)
			if tc.same {
				setConfigGeneration(p, 3)
				decisionFixture(p, match.Connection)
			}
			if tc.rebound {
				setConfigGeneration(drift.Connection, 2)
				status := drift.Policy["status"].(map[string]any)
				status["comparison"].(map[string]any)["connectionGeneration"] = 2
				decisionFixture(drift.Policy, drift.Connection)
			}
			reads := policyReads(p, match.Connection, p)
			if tc.gap {
				bad := loadConfigFixture(t, "drift")
				delete(bad.Policy["status"].(map[string]any), "enforcement")
				reads = append(reads, policyReads(bad.Policy, bad.Connection, bad.Policy)...)
			}
			reads = append(reads, policyReads(drift.Policy, drift.Connection, drift.Policy)...)
			reads = append(reads, configResponse{policyGET, http.StatusForbidden})
			text := runConfig(t, 3, reads, "status", "policies/app-read", "--connection", "handoff", "--watch", "--poll-interval", "100ms")
			words := strings.Join(strings.Fields(text), " ")
			if !strings.Contains(words, "Observe does not correct drift") || !strings.Contains(words, "cannot identify the writer") ||
				strings.Contains(words, "Earlier match in this watch") != tc.want ||
				tc.want && !strings.Contains(words, "generation 3, same target · "+when.Format(time.RFC3339)) {
				t.Fatal(text)
			}
		})
	}
}
