package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

const (
	configAPI       = "/apis/config.kubebao.org/v1alpha1/"
	configScope     = configAPI + "namespaces/platform/"
	policyGET       = configScope + "openbaopolicies/app-read"
	connectionGET   = configScope + "openbaoconnections/handoff"
	policiesLIST    = configScope + "openbaopolicies?limit=100"
	connectionsLIST = configScope + "openbaoconnections?limit=100"
)

// The scripted server rejects discovery, extra reads, broader scopes and writes.
// An integer response represents a failed Kubernetes read.
type configResponse struct {
	uri  string
	body any
}

func policyReads(policy, connection, confirm any) []configResponse {
	return []configResponse{{policyGET, policy}, {connectionGET, connection}, {policyGET, confirm}}
}

func runConfig(t *testing.T, want int, script []configResponse, args ...string) string {
	t.Helper()
	var calls atomic.Int32
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		index := int(calls.Add(1)) - 1
		if index >= len(script) || r.Method != http.MethodGet || r.URL.RequestURI() != script[index].uri {
			t.Errorf("unexpected config request %d: %s %s", index+1, r.Method, r.URL.RequestURI())
			http.Error(w, "PRIVATE_CANARY", http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		if code, ok := script[index].body.(int); ok {
			w.WriteHeader(code)
			_, _ = fmt.Fprint(w, `{"kind":"Status","apiVersion":"v1","message":"PRIVATE_CANARY"}`)
			return
		}
		if err := json.NewEncoder(w).Encode(script[index].body); err != nil {
			t.Error(err)
		}
	}))
	t.Cleanup(api.Close)
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	cfg := statusConfig(t, api.URL)
	argv := append([]string{"config", "-n", "platform", "--kubeconfig", cfg}, args...)
	if slices.Contains(args, "-A") {
		argv = append([]string{"config", "--kubeconfig", cfg}, args...)
	}
	var stdout, stderr bytes.Buffer
	got := execute(ctx, "kubectl-kubebao", argv, &stdout, &stderr)
	checkConfigOutput(t, stdout.String()+stderr.String(), api.URL)
	if got != want || int(calls.Load()) != len(script) || (got == 0) != (stderr.Len() == 0) {
		t.Fatalf("%v got exit %d and %d reads, want %d and %d: %s\n%s", args, got, calls.Load(), want, len(script), &stderr, &stdout)
	}
	if slices.Contains(args, "json") && strings.Contains(stdout.String(), cfg) {
		t.Fatal("local kubeconfig path leaked into JSON")
	}
	return stdout.String()
}

func decodeReport[T any](t *testing.T, raw, command string, exit int) T {
	t.Helper()
	var result T
	var common envelope
	if err := json.Unmarshal([]byte(raw), &result); err != nil {
		t.Fatalf("%s invalid JSON: %v", command, err)
	}
	if err := json.Unmarshal([]byte(raw), &common); err != nil || common.SchemaVersion != "v1" || common.Command != command ||
		common.ExitCode != exit || common.ResultCode == "" || common.Reason == "" || strings.ContainsAny(common.Reason, " .") ||
		common.StartedAt.IsZero() || common.CompletedAt.Before(common.StartedAt) || common.Findings == nil ||
		common.MissingEvidence == nil || common.Collection == nil || common.Target.Context != "fixture" || strings.Contains(raw, "\x1b") {
		t.Fatalf("%s invalid common result: %v %s", command, err, raw)
	}
	return result
}

// These projected objects represent consecutive operator observations after
// one write. Only sync times move into the test clock's freshness window.
func postWriteFixture(t *testing.T) map[string]map[string]any {
	t.Helper()
	data, err := os.ReadFile("testdata/config-post-write.json")
	if err != nil {
		t.Fatal(err)
	}
	var objects map[string]map[string]any
	if err := json.Unmarshal(data, &objects); err != nil {
		t.Fatal(err)
	}
	now := time.Now().Add(-time.Minute).UTC().Format(time.RFC3339)
	for _, resource := range objects {
		resource["status"].(map[string]any)["lastSyncTime"] = now
	}
	for _, key := range []string{"postwrite", "confirmed"} {
		decisionFixture(objects[key], objects["connection"])
	}
	return objects
}

func TestConfigPolicyReadScopes(t *testing.T) {
	t.Parallel()
	f := loadConfigFixture(t, "compare")
	single := []configResponse{{policyGET, f.Policy}}
	raw := runConfig(t, 0, single, "status", "policy/app-read", "-o", "json")
	status := decodeReport[configReport](t, raw, "config status", 0)
	if status.Policy == nil || status.Policy.Mode != "Observe" || status.Policy.ModeSource != "resource" ||
		status.Connection != nil || status.Target.ConnectionName != "" || status.Verification != nil ||
		status.Policy.DeletionPolicy != "Retain" || len(status.Collection) != 1 || status.Target.UID != status.Policy.UID {
		t.Fatalf("unexpected basic status: %s", raw)
	}
	text := runConfig(t, 0, single, "status", "policy/app-read")
	for _, want := range []string{
		"Connection not checked",
		"kubectl kubebao config check policy/app-read -n platform --connection handoff --require match",
		"context fixture",
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("missing %q: %s", want, text)
		}
	}
	selected := policyReads(f.Policy, f.Connection, f.Policy)
	raw = runConfig(t, 0, selected, "status", "policy/app-read", "--connection", "handoff", "-o", "json")
	status = decodeReport[configReport](t, raw, "config status", 0)
	if status.Verification == nil || status.Verification.ResultCode != "satisfied" ||
		status.Connection == nil || status.Target.ConnectionUID != status.Connection.UID ||
		status.Target.Kind != "OpenBaoPolicy" || len(status.Collection) != 3 ||
		status.Collection[2].UID != status.Target.UID {
		t.Fatalf("unbound verification: %s", raw)
	}
	for _, verb := range []string{"status", "doctor", "check"} {
		args := []string{verb, "policy/app-read", "--connection", "other", "-o", "json"}
		if verb == "check" {
			args = append(args, "--require", "match", "--wait")
		}
		raw = runConfig(t, 3, single, args...)
		result := decodeReport[configReport](t, raw, "config "+verb, 3)
		if result.Reason != "connection_name_mismatch" || result.Connection != nil || result.Policy == nil ||
			result.Target.ConnectionName != "other" {
			t.Fatalf("followed a different binding: %s", raw)
		}
	}
}

func TestExplicitModeAndRetentionRequired(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ mode, defaultMode, deletion string }{
		{"", "", "Retain"},
		{"", "Observe", "Retain"},
		{"", "Enforce", "Retain"},
		{"Observe", "Enforce", "Delete"},
		{"Enforce", "Observe", "Delete"},
	} {
		f := loadConfigFixture(t, "compare")
		if tc.mode == "Enforce" {
			f = loadConfigFixture(t, "enforce")
		}
		spec := f.Policy["spec"].(map[string]any)
		spec["deletionPolicy"] = tc.deletion
		if tc.mode == "" {
			delete(spec, "driftPolicy")
		}
		if tc.defaultMode != "" {
			f.Connection["spec"].(map[string]any)["defaultDriftPolicy"] = tc.defaultMode
		}
		r := runPolicyCheck(t, 3, policyReads(f.Policy, f.Connection, f.Policy))
		if r.Established == nil || *r.Established || r.Policy == nil || tc.mode == "" && r.Policy.Mode != "" {
			t.Fatalf("unsafe mode or retention: %+v", r.Policy)
		}
	}
}

func TestConfigCompletionListsOnlyTheRequestedKind(t *testing.T) {
	t.Parallel()
	f := loadConfigFixture(t, "compare")
	var count atomic.Int32
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		count.Add(1)
		w.Header().Set("Content-Type", "application/json")
		if r.Method != http.MethodGet {
			t.Errorf("unexpected completion method: %s", r.Method)
		}
		switch r.URL.RequestURI() {
		case policiesLIST:
			restartJSON(t, w, configPage("OpenBaoPolicy", "", f.Policy))
		case connectionsLIST:
			restartJSON(t, w, configPage("OpenBaoConnection", "", f.Connection))
		default:
			t.Errorf("completion broadened the scope: %s", r.URL)
			http.Error(w, "PRIVATE_CANARY", http.StatusForbidden)
		}
	}))
	t.Cleanup(api.Close)
	cfg := statusConfig(t, api.URL)
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"policy/ap"}, "policy/app-read"},
		{[]string{"connection/han"}, "connection/handoff"},
		{[]string{"connections/han"}, "connections/handoff"},
		{[]string{"policies/ap"}, "policies/app-read"},
		{[]string{"policy/app-read", "--connection", "h"}, "handoff"},
	} {
		var out, stderr bytes.Buffer
		before := count.Load()
		args := append([]string{"__complete", "config", "status", "-n", "platform", "--kubeconfig", cfg}, tc.args...)
		if code := execute(t.Context(), "kubectl-kubebao", args, &out, &stderr); code != 0 ||
			strings.TrimSpace(out.String()) != tc.want+"\n:4" || count.Load() != before+1 {
			t.Fatalf("completion %v: %s %s", tc.args, &out, &stderr)
		}
	}
}

func TestInitialAbsenceAndPinnedDeletion(t *testing.T) {
	t.Parallel()
	f := loadConfigFixture(t, "compare")
	inventory := inventoryFile(t, f.Inventory)
	for _, args := range [][]string{
		{"status", "policy/app-read", "--connection", "handoff"},
		{"doctor", "policy/app-read", "--connection", "handoff"},
		{"check", "policy/app-read", "--connection", "handoff", "--require", "match", "--wait"},
		{"adoption", "compare", "--inventory", inventory},
		{"adoption", "verify", "--inventory", inventory, "--mode", "Observe"},
	} {
		for _, tc := range []struct {
			name      string
			reads     []configResponse
			code      int
			reason    string
			discovery string
		}{
			{"initial", []configResponse{{policyGET, http.StatusNotFound}}, 1, "policy_not_found", "policies"},
			{
				"missing binding",
				[]configResponse{{policyGET, f.Policy}, {connectionGET, http.StatusNotFound}},
				3, "connection_not_found", "connections",
			},
			{"confirmation", policyReads(f.Policy, f.Connection, http.StatusNotFound), 3, "confirmation_deleted", "policies"},
		} {
			t.Run(args[0]+"/"+args[1]+"/"+tc.name, func(t *testing.T) {
				raw := runConfig(t, tc.code, tc.reads, append(args, "-o", "json")...)
				var r configReport
				if err := json.Unmarshal([]byte(raw), &r); err != nil || r.SchemaVersion != "v1" || r.ExitCode != tc.code ||
					r.Reason != tc.reason || (r.Target.UID == "") != (tc.code == 1) || (r.ResultCode == "not_found") != (tc.code == 1) {
					t.Fatal(raw)
				}
				text := runConfig(t, tc.code, tc.reads, args...)
				if !strings.Contains(text, "kubectl kubebao config list "+tc.discovery+" -n platform") || strings.Contains(text, "✓") {
					t.Fatal(text)
				}
			})
		}
	}
	for _, verb := range []string{"status", "doctor"} {
		raw := runConfig(t, 1, []configResponse{{connectionGET, http.StatusNotFound}}, verb, "connection/handoff", "-o", "json")
		if r := decodeReport[configReport](t, raw, "config "+verb, 1); r.Reason != "connection_not_found" || r.ResultCode != "not_found" {
			t.Fatal(raw)
		}
	}
}

func TestConfigResourceSpellings(t *testing.T) {
	t.Parallel()
	f := loadConfigFixture(t, "compare")
	for _, tc := range []struct {
		singular, plural, name, get, list string
		row                               map[string]any
	}{
		{"policy", "policies", "app-read", policyGET, policiesLIST, f.Policy},
		{"connection", "connections", "handoff", connectionGET, connectionsLIST, f.Connection},
	} {
		for _, kind := range []string{tc.singular, tc.plural} {
			list := []configResponse{{tc.list, configPage(tc.row["kind"].(string), "", tc.row)}}
			raw := runConfig(t, 0, list, "list", kind, "-o", "json")
			decodeReport[configListReport](t, raw, "config list "+tc.plural, 0)
			for _, verb := range []string{"status", "doctor"} {
				raw = runConfig(t, 0, []configResponse{{tc.get, tc.row}}, verb, kind+"/"+tc.name, "-o", "json")
				r := decodeReport[configReport](t, raw, "config "+verb, 0)
				if r.Target.Name != tc.name || r.Target.Namespace != "platform" {
					t.Fatal("wrong resource selected")
				}
			}
		}
	}
	raw := runConfig(
		t,
		0,
		policyReads(f.Policy, f.Connection, f.Policy),
		"check",
		"policies/app-read",
		"--require",
		"match",
		"--connection",
		"handoff",
		"-o",
		"json",
	)
	decodeReport[checkReport](t, raw, "config check", 0)
}
