package cli

import (
	"net/http"
	"strings"
	"testing"
)

func configPage(kind, token string, items ...map[string]any) map[string]any {
	return map[string]any{
		"apiVersion": "config.kubebao.org/v1alpha1", "kind": kind + "List",
		"metadata": map[string]any{"resourceVersion": "14", "continue": token},
		"items":    append([]map[string]any{}, items...),
	}
}

func TestConfigListPartialAndEmpty(t *testing.T) {
	t.Parallel()
	f := loadConfigFixture(t, "drift")
	for _, tc := range []struct {
		name, reason string
		reads        []configResponse
		exit, count  int
	}{
		{"empty", "collected", []configResponse{{policiesLIST, configPage("OpenBaoPolicy", "")}}, 0, 0},
		{"denied", "policies_denied", []configResponse{{policiesLIST, http.StatusForbidden}}, 3, 0},
		{"partial", "policies_denied", []configResponse{
			{policiesLIST, configPage("OpenBaoPolicy", "PRIVATE_CANARY", f.Policy)},
			{configScope + "openbaopolicies?continue=PRIVATE_CANARY&limit=100", http.StatusForbidden},
		}, 3, 1},
		{"uninterpretable", "policies_invalid", []configResponse{{policiesLIST, configPage("OpenBaoPolicy", "", f.Connection)}}, 3, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			raw := runConfig(t, tc.exit, tc.reads, "list", "policies", "-o", "json")
			r := decodeReport[configListReport](t, raw, "config list policies", tc.exit)
			if r.Policies == nil || r.Connections != nil || len(*r.Policies) != tc.count ||
				r.Reason != tc.reason || r.AllNamespaces || r.Target.Namespace != "platform" ||
				(tc.count != 0 && (len(r.Findings) == 0 || (*r.Policies)[0].Name != "app-read")) {
				t.Fatalf("wrong list scope or loss of partial evidence: %s", raw)
			}
			text := runConfig(t, tc.exit, tc.reads, "list", "policies")
			if strings.Contains(text, "No OpenBaoPolicy objects found") != (tc.name == "empty") ||
				strings.Contains(text, "Incomplete list") != (tc.exit == 3) ||
				(tc.count != 0 && !strings.Contains(text, "DriftDetected")) {
				t.Fatal(text)
			}
		})
	}
}

func TestConfigConnectionListScopesAndOrdering(t *testing.T) {
	t.Parallel()
	const all = configAPI + "openbaoconnections?limit=100"
	first, second := loadConfigFixture(t, "compare").Connection, loadConfigFixture(t, "compare").Connection
	meta := second["metadata"].(map[string]any)
	meta["namespace"], meta["uid"] = "accounts", "another-uid"
	reads := []configResponse{{all, configPage("OpenBaoConnection", "", first, second)}}
	raw := runConfig(t, 0, reads, "list", "connections", "-A", "-o", "json")
	r := decodeReport[configListReport](t, raw, "config list connections", 0)
	if !r.AllNamespaces || r.Target.Namespace != "" || r.Connections == nil || r.Policies != nil || len(*r.Connections) != 2 ||
		(*r.Connections)[0].Namespace != "accounts" || (*r.Connections)[1].Namespace != "platform" {
		t.Fatalf("wrong all-namespace result: %s", raw)
	}
	output := runConfig(t, 0, reads, "list", "connections", "-A")
	if !strings.Contains(output, "config status connection/handoff -n accounts") || !strings.Contains(output, "all namespaces") {
		t.Fatal(output)
	}
	reads = []configResponse{{connectionsLIST, configPage("OpenBaoConnection", "", first)}}
	output = runConfig(t, 0, reads, "list", "connections", "-v")
	if !strings.Contains(output, "LAST SYNC") || !strings.Contains(output, "UID") || !strings.Contains(output, "namespace platform") {
		t.Fatal(output)
	}
}

func failedConnection(t *testing.T) map[string]any {
	t.Helper()
	c := loadConfigFixture(t, "compare").Connection
	ready := c["status"].(map[string]any)["conditions"].([]any)[0].(map[string]any)
	ready["status"], ready["reason"], ready["message"] = "False", "LoginFailed", "PRIVATE_CANARY"
	return c
}

func TestConnectionDiagnosisAndDependentScope(t *testing.T) {
	t.Parallel()
	conn := failedConnection(t)
	single := []configResponse{{connectionGET, conn}}
	status := runConfig(t, 0, single, "status", "connection/handoff")
	if !strings.Contains(status, "Ready=False") || !strings.Contains(status, "(last reported)") {
		t.Fatal(status)
	}
	doctor := runConfig(t, 2, single, "doctor", "connection/handoff")
	if !strings.Contains(doctor, "KBAO-CONFIG-001") || !strings.Contains(doctor, "Connection blocked") ||
		!strings.Contains(doctor, "kubectl -n platform get openbaoconnections.config.kubebao.org handoff") {
		t.Fatal(doctor)
	}
	raw := runConfig(t, 0, single, "doctor", "connection/handoff", "--fail-on", "none", "-o", "json")
	if r := decodeReport[configReport](
		t,
		raw,
		"config doctor",
		0,
	); len(r.Findings) != 1 || r.Dependents != nil ||
		r.FailureThreshold != "none" {
		t.Fatal(raw)
	}
	confirmed := loadConfigFixture(t, "drift").Policy
	unverified := loadConfigFixture(t, "legacy").Policy
	other := loadConfigFixture(t, "compare").Policy
	for name, obj := range map[string]map[string]any{"unverified": unverified, "foreign": other} {
		meta := obj["metadata"].(map[string]any)
		meta["name"], meta["uid"] = name, "uid-"+name
	}
	other["spec"].(map[string]any)["connectionRef"].(map[string]any)["name"] = "foreign"
	body := configPage("OpenBaoPolicy", "", unverified, other, confirmed)
	reads := []configResponse{{connectionGET, conn}, {policiesLIST, body}}
	raw = runConfig(t, 3, reads, "doctor", "connection/handoff", "--dependents", "-o", "json")
	r := decodeReport[configReport](t, raw, "config doctor", 3)
	d := r.Dependents
	if d == nil || !d.Complete || len(d.Confirmed) != 1 || d.Confirmed[0].Name != "app-read" || len(d.Unverified) != 1 ||
		d.Unverified[0].Name != "unverified" || len(r.Findings) != 2 || strings.Contains(raw, "foreign") {
		t.Fatalf("relationship scope incorrect: %s", raw)
	}
	text := runConfig(t, 3, reads, "doctor", "connection/handoff", "--dependents")
	if !strings.Contains(text, "Confirmed binding (1)") || !strings.Contains(text, "Unverified binding (1)") ||
		!strings.Contains(text, "DriftDetected") || strings.Contains(text, "foreign") {
		t.Fatal(text)
	}
	reads = []configResponse{{connectionGET, conn}, {policiesLIST, http.StatusForbidden}}
	raw = runConfig(t, 3, reads, "doctor", "connection/handoff", "--dependents", "-o", "json", "--fail-on", "none")
	r = decodeReport[configReport](t, raw, "config doctor", 3)
	if r.Reason != "policies_denied" || r.Dependents == nil || r.Dependents.Complete || len(r.Findings) != 1 {
		t.Fatal(raw)
	}
}

func TestConfigReportExplainsMissingAndDifferentPolicies(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ action, want string }{
		{"Create", "The policy is missing in OpenBao."}, {"Update", "The policy text differs."},
	} {
		f := loadConfigFixture(t, "drift")
		c := f.Policy["status"].(map[string]any)["comparison"].(map[string]any)
		if tc.action == "Create" {
			c["action"], c["differingFields"] = "Create", []string{}
			decisionFixture(f.Policy, f.Connection)
		}
		reads := policyReads(f.Policy, f.Connection, f.Policy)
		for _, verb := range []string{"status", "doctor", "check"} {
			args := []string{verb, "policy/app-read", "--connection", "handoff"}
			code := 2
			if verb == "status" {
				code = 0
			}
			if verb == "check" {
				args = append(args, "--require", "match")
			}
			text := runConfig(t, code, reads, args...)
			if i := strings.Index(text, tc.want); i < 0 || strings.Count(text[:i], "\n") > 4 {
				t.Fatalf("missing decisive %s outcome at the top: %s", tc.action, text)
			}
		}
	}
	conn := failedConnection(t)
	delete(conn["status"].(map[string]any), "lastSyncTime")
	text := runConfig(t, 3, []configResponse{{connectionGET, conn}}, "doctor", "connection/handoff")
	if strings.Contains(text, "unknown · unknown") || !strings.Contains(text, "(last reported)") {
		t.Fatal(text)
	}
}

func TestMissingModeRequiresReview(t *testing.T) {
	t.Parallel()
	healthy := loadConfigFixture(t, "compare").Policy
	delete(healthy["spec"].(map[string]any), "driftPolicy")
	other := loadConfigFixture(t, "drift").Policy
	meta := other["metadata"].(map[string]any)
	meta["name"], meta["uid"] = "z-drift", "uid-drift"
	page := configPage("OpenBaoPolicy", "", other, healthy)
	reads := []configResponse{{policiesLIST, page}}
	text := runConfig(t, 0, reads, "list", "policies", "--max-age", "5m")
	if !strings.Contains(text, "mode unconfirmed") || strings.Contains(text, "inherited") ||
		!strings.Contains(text, "config status policy/app-read -n platform --max-age 5m0s") {
		t.Fatal(text)
	}
	raw := runConfig(t, 0, reads, "list", "policies", "-o", "json")
	result := decodeReport[configListReport](t, raw, "config list policies", 0)
	if p := (*result.Policies)[0]; p.Mode != "" || p.ModeSource != "unknown" || p.LastSyncAgeSeconds == nil {
		t.Fatal(raw)
	}
	text = runConfig(t, 3, []configResponse{{policyGET, healthy}}, "doctor", "policy/app-read")
	if !strings.Contains(text, "mode unconfirmed") || strings.Contains(text, "inherited") {
		t.Fatal(text)
	}
}

func TestExcludedPoliciesAreNotDependents(t *testing.T) {
	t.Parallel()
	f := loadConfigFixture(t, "compare")
	shared := loadConfigFixture(t, "compare").Policy
	slash := loadConfigFixture(t, "compare").Policy
	for name, obj := range map[string]map[string]any{"shared": shared, "slash": slash} {
		meta := obj["metadata"].(map[string]any)
		meta["name"], meta["uid"] = name, "uid-"+name
	}
	shared["spec"].(map[string]any)["connectionRef"].(map[string]any)["kind"] = "ClusterOpenBaoConnection"
	slash["spec"].(map[string]any)["openBaoNamespace"] = "team/"
	for _, reads := range [][]configResponse{
		{{policiesLIST, configPage("OpenBaoPolicy", "", shared, f.Policy, slash)}},
		{
			{policiesLIST, configPage("OpenBaoPolicy", "PRIVATE_CANARY", shared, f.Policy)},
			{configScope + "openbaopolicies?continue=PRIVATE_CANARY&limit=100", configPage("OpenBaoPolicy", "", slash)},
		},
	} {
		checkMixedList(t, f, reads)
	}
}

func checkMixedList(t *testing.T, f configFixture, reads []configResponse) {
	t.Helper()
	raw := runConfig(t, 3, reads, "list", "policies", "-o", "json")
	list := decodeReport[configListReport](t, raw, "config list policies", 3)
	if list.Policies == nil || len(*list.Policies) != 1 || (*list.Policies)[0].Name != "app-read" || len(list.Excluded) != 2 ||
		list.Reason != "policies_partial" {
		t.Fatal(raw)
	}
	for _, excluded := range list.Excluded {
		if excluded.Namespace != "platform" ||
			excluded.Reason != "unsupported_connection_ref" && excluded.Reason != "unsupported_openbao_namespace" {
			t.Fatal(raw)
		}
	}
	reads = append([]configResponse{{connectionGET, f.Connection}}, reads...)
	raw = runConfig(t, 3, reads, "doctor", "connection/handoff", "--dependents", "-o", "json")
	deps := decodeReport[configReport](t, raw, "config doctor", 3).Dependents
	if deps == nil || deps.Complete || len(deps.Confirmed) != 1 || len(deps.Unverified) != 0 || len(deps.Excluded) != 2 {
		t.Fatal(raw)
	}
	text := runConfig(t, 3, reads, "doctor", "connection/handoff", "--dependents")
	if !strings.Contains(text, "platform/shared") || !strings.Contains(text, "platform/slash") ||
		!strings.Contains(text, "Confirmed binding (1)") || strings.Contains(text, "No policies reference") {
		t.Fatal(text)
	}
}
