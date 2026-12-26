package cli

import (
	"net/http"
	"strings"
	"testing"
	"time"
)

func decisionFixture(policy, connection map[string]any) {
	meta := policy["metadata"].(map[string]any)
	conn := connection["metadata"].(map[string]any)
	spec := policy["spec"].(map[string]any)
	status := policy["status"].(map[string]any)
	e := map[string]any{
		"policyUID": meta["uid"], "throughGeneration": meta["generation"],
		"connectionName": conn["name"], "connectionKind": "OpenBaoConnection", "connectionNamespace": conn["namespace"],
		"connectionUID": conn["uid"], "connectionGeneration": conn["generation"],
		"clusterID": connection["status"].(map[string]any)["clusterID"], "openBaoNamespace": "", "path": "sys/policies/acl/app-read",
		"version": 4, "inputDigest": strings.Repeat("a", 64),
	}
	at := time.Now().UTC().Add(-5 * time.Minute).Format(time.RFC3339)
	if spec["driftPolicy"] == "Observe" {
		action := status["comparison"].(map[string]any)["action"]
		e["state"], e["reason"], e["reviewAction"], e["reviewStartedAt"] = "Observed", "Compared", action, at
		if action == "Create" {
			delete(e, "version")
		}
	} else {
		spec["initialSyncPolicy"] = "RequireMatch"
		e["state"], e["reason"], e["initialSyncPolicy"] = "Established", "Verified", "RequireMatch"
		e["activationGeneration"], e["establishedAt"] = meta["generation"], at
	}
	status["enforcement"] = e
}

func heldFixture(t *testing.T, reason string) configFixture {
	t.Helper()
	f := loadConfigFixture(t, "enforce")
	status := f.Policy["status"].(map[string]any)
	e := status["enforcement"].(map[string]any)
	e["state"], e["reason"] = "Held", reason
	status["conditions"] = []any{
		map[string]any{"type": "Ready", "status": "False", "observedGeneration": 2, "reason": "EnforcementHeld"},
		map[string]any{"type": "Stalled", "status": "True", "observedGeneration": 2, "reason": "EnforcementHeld"},
	}
	return f
}

func TestHoldStopsWaitEvenAfterMatch(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ reason, advice string }{
		{"TargetMissing", "No recreation is pending"},
		{"TargetExpiring", "Preserve the expiry"},
		{"Interrupted", "audit history"},
		{"BindingChanged", "connection UID"},
	} {
		t.Run(tc.reason, func(t *testing.T) {
			f := heldFixture(t, tc.reason)
			reads := policyReads(f.Policy, f.Connection, f.Policy)
			inventory := inventoryFile(t, f.Inventory)
			for _, args := range [][]string{
				{"check", "policy/app-read", "--connection", "handoff", "--require", "match", "--wait"},
				{"check", "policy/app-read", "--connection", "handoff", "--require", "established", "--wait"},
				{"status", "policy/app-read", "--connection", "handoff"},
				{"doctor", "policy/app-read", "--connection", "handoff", "--fail-on", "none"},
				{"adoption", "compare", "--inventory", inventory},
				{"adoption", "verify", "--inventory", inventory, "--mode", "Enforce"},
			} {
				code := 3
				if args[0] == "status" {
					code = 0
				}
				raw := runConfig(t, code, reads, append(args, "-o", "json")...)
				for _, want := range []string{
					`"state":"Held"`, `"reason":"enforcement_held"`, `"action":"None"`, `"established":false`, `"resultCode":"blocked"`,
				} {
					if !strings.Contains(raw, want) {
						t.Fatalf("missing %s: %s", want, raw)
					}
				}
				if args[0] == "check" && (!strings.Contains(raw, `"waitResult":"stopped"`) || !strings.Contains(raw, `"attempts":1`)) {
					t.Fatal(raw)
				}
				text := strings.Join(strings.Fields(runConfig(t, code, reads, args...)), " ")
				if args[0] == "check" && !strings.Contains(text, "Blocked · ") ||
					!strings.Contains(text, tc.reason) || !strings.Contains(text, tc.advice) || strings.Contains(text, "✓") ||
					strings.Contains(text, "Wait for") || strings.Contains(text, "--wait") ||
					strings.Contains(text, "Action under Enforce") {
					t.Fatal(text)
				}
			}
		})
	}
}

func TestVerifiedEstablishmentIsSeparateFromObservation(t *testing.T) {
	t.Parallel()
	f := loadConfigFixture(t, "enforce")
	reads := policyReads(f.Policy, f.Connection, f.Policy)
	raw := runConfig(t, 0, []configResponse{{policyGET, f.Policy}}, "status", "policy/app-read", "-o", "json")
	if strings.Contains(raw, `"established":`) || !strings.Contains(raw, `"state":"Established"`) {
		t.Fatal(raw)
	}
	for _, requirement := range []string{"match", "established"} {
		raw = runConfig(t, 0, reads, "check", "policy/app-read", "--connection", "handoff", "--require", requirement, "-o", "json")
		if !strings.Contains(raw, `"established":true`) || !strings.Contains(raw, `"resultCode":"satisfied"`) {
			t.Fatal(raw)
		}
	}
	observe := loadConfigFixture(t, "observe")
	r := runPolicyCheck(t, 0, policyReads(observe.Policy, observe.Connection, observe.Policy))
	if r.Established == nil || *r.Established {
		t.Fatal("Observe match cannot establish enforcement")
	}
	raw = runConfig(t, 3, policyReads(observe.Policy, observe.Connection, observe.Policy),
		"check", "policy/app-read", "--connection", "handoff", "--require", "established", "--wait", "-o", "json")
	rejected := decodeReport[checkReport](t, raw, "config check", 3)
	if rejected.Established == nil || *rejected.Established || rejected.Reason != "enforcement_not_requested" ||
		rejected.WaitResult != "stopped" {
		t.Fatal(raw)
	}
}

func TestUnsafeDecisionCannotPass(t *testing.T) {
	t.Parallel()
	for _, key := range []string{"missing", "initialSyncPolicy", "connectionUID", "throughGeneration", "inputDigest", "state"} {
		t.Run(key, func(t *testing.T) {
			f := loadConfigFixture(t, "enforce")
			status := f.Policy["status"].(map[string]any)
			e := status["enforcement"].(map[string]any)
			switch key {
			case "missing":
				delete(status, "enforcement")
			case "initialSyncPolicy":
				delete(f.Policy["spec"].(map[string]any), key)
			case "connectionUID":
				e[key] = "another-connection"
			case "throughGeneration":
				e[key] = 1
			default:
				e[key] = "PRIVATE_CANARY"
			}
			r := runPolicyCheck(t, 3, policyReads(f.Policy, f.Connection, f.Policy))
			if r.Established == nil || *r.Established || r.Comparison == nil || r.ResultCode == "satisfied" {
				t.Fatal("invalid decision lost comparison or passed")
			}
		})
	}
}

func TestGuardEvidenceAcrossReads(t *testing.T) {
	t.Parallel()
	f := loadConfigFixture(t, "enforce")
	held := heldFixture(t, "TargetMissing")
	for _, pair := range [][2]map[string]any{{held.Policy, f.Policy}, {f.Policy, held.Policy}} {
		r := runPolicyCheck(t, 3, policyReads(pair[0], f.Connection, pair[1]), "--wait", "--wait-timeout", "500ms")
		if !r.held() && r.FirstHoldReason != "TargetMissing" {
			t.Fatal("lost the original hold reason")
		}
		if r.Established == nil || *r.Established || r.WaitResult != "stopped" || r.Attempts != 1 || r.Comparison == nil {
			t.Fatal("a mixed hold cannot establish enforcement or restart the wait")
		}
	}
}

func TestHoldRetainsDeniedConfirmation(t *testing.T) {
	t.Parallel()
	f := heldFixture(t, "VerificationFailed")
	status := f.Policy["status"].(map[string]any)
	status["problem"] = map[string]any{"source": "OpenBao", "stage": "Verify", "code": "Forbidden"}
	reads := policyReads(f.Policy, f.Connection, http.StatusForbidden)
	r := runPolicyCheck(t, 3, reads, "--wait")
	if r.Reason != "confirmation_denied" || !r.held() || r.Policy.Problem == nil || r.Comparison == nil || r.WaitResult != "stopped" {
		t.Fatalf("lost the read failure or earlier report: %+v", r)
	}
	raw := runConfig(t, 3, reads, "check", "policy/app-read", "--require", "match", "--connection", "handoff")
	text := strings.Join(strings.Fields(raw), " ")
	for _, want := range []string{"Kubernetes denied", "VerificationFailed", "OpenBao/Verify/Forbidden", "unverified"} {
		if !strings.Contains(text, want) {
			t.Fatal(text)
		}
	}
}

func TestIncompleteHoldDoesNotInventBinding(t *testing.T) {
	t.Parallel()
	f := heldFixture(t, "TargetMissing")
	status := f.Policy["status"].(map[string]any)
	status["enforcement"].(map[string]any)["inputDigest"] = "PRIVATE_CANARY"
	reads := policyReads(f.Policy, f.Connection, f.Policy)
	args := []string{"check", "policy/app-read", "--require", "match", "--connection", "handoff", "--wait", "-v"}
	raw := runConfig(t, 3, reads, append(args, "-o", "json")...)
	if !strings.Contains(raw, `"enforcementIssue":"enforcement_invalid"`) ||
		!strings.Contains(raw, `"enforcement":{"state":"Held","reason":"TargetMissing"}`) ||
		!strings.Contains(raw, `"attempts":1`) || !strings.Contains(raw, `"established":false`) {
		t.Fatal(raw)
	}
	text := runConfig(t, 3, reads, args...)
	if !strings.Contains(text, "TargetMissing") || strings.Contains(text, "Decision binding") ||
		strings.Contains(text, "Decision target") || strings.Contains(text, "generation 0") {
		t.Fatal(text)
	}
}

func TestObserveNeedsDecisionForMatch(t *testing.T) {
	t.Parallel()
	f := loadConfigFixture(t, "observe")
	delete(f.Policy["status"].(map[string]any), "enforcement")
	r := runPolicyCheck(t, 3, policyReads(f.Policy, f.Connection, f.Policy), "--wait")
	if r.Reason != "enforcement_missing" || r.ResultCode != "incomplete" || r.Comparison == nil ||
		r.Established == nil || *r.Established || r.WaitResult != "stopped" || r.Attempts != 1 {
		t.Fatalf("unexpected legacy observation: %+v", r)
	}
}

func TestListExcludesUnsupportedDecisionAlongsideHold(t *testing.T) {
	t.Parallel()
	f := heldFixture(t, "TargetMissing")
	other := loadConfigFixture(t, "enforce").Policy
	meta := other["metadata"].(map[string]any)
	meta["name"], meta["uid"] = "other", "uid-other"
	decision := other["status"].(map[string]any)["enforcement"].(map[string]any)
	decision["policyUID"], decision["state"] = meta["uid"], "PRIVATE_CANARY"
	reads := []configResponse{{policiesLIST, configPage("OpenBaoPolicy", "", other, f.Policy)}}
	raw := runConfig(t, 3, reads, "list", "policies", "-o", "json")
	list := decodeReport[configListReport](t, raw, "config list policies", 3)
	if list.Policies == nil || len(*list.Policies) != 1 || len(list.Excluded) != 1 ||
		list.Excluded[0].Reason != "unsupported_enforcement" || list.Excluded[0].Name != "other" ||
		strings.Contains(raw, `"established":`) {
		t.Fatal(raw)
	}
	text := runConfig(t, 3, reads, "list", "policies")
	if !strings.Contains(text, "TargetMissing") || !strings.Contains(text, "platform/other") {
		t.Fatal(text)
	}
}
