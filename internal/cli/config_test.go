package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

type configFixture struct {
	Inventory, Connection, Policy map[string]any
}

func loadConfigFixture(t *testing.T, name string) configFixture {
	t.Helper()
	data, err := os.ReadFile("testdata/config.json")
	if err != nil {
		t.Fatal(err)
	}
	var samples map[string]map[string]any
	if err := json.Unmarshal(data, &samples); err != nil {
		t.Fatal(err)
	}
	sample := "observe"
	switch name {
	case "enforce", "legacy", "paused":
		sample = name
	case "drift", "verify drift":
		sample = "different"
	case "unexpected database":
		sample = "pending-password"
	}
	f := configFixture{Inventory: samples["inventory"], Connection: samples["connection"], Policy: samples[sample]}
	// Move producer times into the default age window without changing the condition transition times.
	now := time.Now().UTC()
	f.Inventory["exportedAt"] = now.Add(-15 * time.Minute).Format(time.RFC3339)
	f.Connection["status"].(map[string]any)["lastSyncTime"] = now.Add(-12 * time.Minute).Format(time.RFC3339)
	f.Policy["status"].(map[string]any)["lastSyncTime"] = now.Add(-time.Minute).Format(time.RFC3339)
	f.Policy["spec"].(map[string]any)["hcl"] = "PRIVATE_CANARY"
	f.Connection["spec"].(map[string]any)["auth"] = map[string]any{"role": "PRIVATE_CANARY"}
	f.Connection["spec"].(map[string]any)["address"] = "https://PRIVATE_CANARY"
	if sample == "enforce" || sample == "paused" || sample == "observe" || sample == "different" {
		decisionFixture(f.Policy, f.Connection)
	}
	return f
}

func inventoryFile(t *testing.T, data any) string {
	t.Helper()
	raw, err := json.Marshal(data)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "inventory.json")
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func configServer(t *testing.T, f configFixture, failure string) (*httptest.Server, *atomic.Int32) {
	t.Helper()
	const prefix = "/apis/config.kubebao.org/v1alpha1/namespaces/platform/"
	paths := []string{"openbaopolicies/app-read", "openbaoconnections/handoff", "openbaopolicies/app-read"}
	var reads atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		step := int(reads.Add(1)) - 1
		if step >= len(paths) || r.Method != http.MethodGet || r.URL.RequestURI() != prefix+paths[step] {
			t.Errorf("unexpected request %d: %s %s", step, r.Method, r.URL.RequestURI())
			http.Error(w, "PRIVATE_CANARY", http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		if failure == "policy_denied" && step == 0 || failure == "connection_denied" && step == 1 ||
			failure == "confirmation_denied" && step == 2 {
			http.Error(w, "PRIVATE_CANARY", http.StatusForbidden)
			return
		}
		object := f.Policy
		if step == 0 && failure == "policy_changed" {
			object = maps.Clone(f.Policy)
			status := maps.Clone(object["status"].(map[string]any))
			delete(status, "comparison")
			object["status"] = status
		}
		if step == 1 {
			object = f.Connection
		}
		if step == 2 && failure == "confirmation_replaced" {
			object["metadata"].(map[string]any)["uid"] = "replacement"
		}
		if err := json.NewEncoder(w).Encode(object); err != nil {
			t.Error(err)
		}
	}))
	t.Cleanup(server.Close)
	return server, &reads
}

func TestConfigAssessmentCommands(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, mode, state, reason string
		code, reads               int
	}{
		{"compare", "", "matching", "no_write", 0, 3},
		{"observe", "Observe", "matching", "no_write", 0, 3},
		{"enforce", "Enforce", "matching", "no_write", 0, 3},
		{"unapplied", "Enforce", "blocked", "mode_mismatch", 3, 3},
		{"drift", "", "changes", "write_pending", 2, 3},
		{"verify drift", "Observe", "changes", "write_pending", 2, 3},
		{"legacy", "", "unknown", "comparison_missing", 3, 3},
		{"legacy first read", "Observe", "unknown", "comparison_missing", 3, 3},
		{"paused", "Enforce", "blocked", "paused", 3, 3},
		{"unexpected database", "", "unknown", "policy_invalid", 3, 1},
		{"pending input", "", "unverified", "unverified_inputs", 3, 3},
		{"different source", "", "unknown", "source_cluster_mismatch", 3, 3},
		{"replaced connection", "Observe", "unknown", "connection_uid_mismatch", 3, 3},
		{"replaced policy", "", "unknown", "confirmation_replaced", 3, 3},
		{"denied policy", "", "unknown", "policy_denied", 3, 1},
		{"denied connection", "", "unknown", "connection_denied", 3, 2},
		{"denied confirmation", "", "unknown", "confirmation_denied", 3, 3},
		{"expired", "", "unknown", "inventory_stale", 3, 0},
		{"future export", "Observe", "unknown", "inventory_time_inconsistent", 3, 0},
		{"expired connection", "", "unknown", "connection_sync_stale", 3, 3},
		{"expired policy", "", "unknown", "policy_sync_stale", 3, 3},
		{"export failure", "", "unknown", "inventory_incomplete", 3, 0},
		{"health denied", "", "unknown", "inventory_incomplete", 3, 0},
		{"ambiguous selection", "", "unknown", "inventory_unsupported", 3, 0},
		{"extra field", "", "unknown", "inventory_unsupported", 3, 0},
		{"database", "", "unknown", "inventory_unsupported", 3, 0},
		{"cluster connection", "", "unknown", "inventory_unsupported", 3, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := loadConfigFixture(t, tc.name)
			f.applyCase(tc.name)
			failure := tc.reason
			if tc.name == "legacy first read" {
				failure = "policy_changed"
			}
			server, reads := configServer(t, f, failure)
			args := []string{"config", "adoption", "compare"}
			if tc.mode != "" {
				args = []string{"config", "adoption", "verify", "--mode", tc.mode}
			}
			args = append(args, "--inventory", inventoryFile(t, f.Inventory), "--kubeconfig", statusConfig(t, server.URL),
				"-n", "platform", "-o", "json", "--color", "always")
			var stdout, stderr bytes.Buffer
			code := Execute(t.Context(), args, &stdout, &stderr)
			var report configReport
			if err := json.Unmarshal(stdout.Bytes(), &report); err != nil {
				t.Fatalf("invalid JSON: %v, stderr %s", err, &stderr)
			}
			if code != tc.code || report.ExitCode != code || report.ResultCode != tc.state || report.Reason != tc.reason ||
				report.SchemaVersion != "v1" || report.APIVersion != "config.kubebao.org/v1alpha1" || int(reads.Load()) != tc.reads ||
				string(report.ExpectedMode) != tc.mode || (stderr.Len() == 0) != (code == 0) {
				t.Fatalf("exit %d, reads %d, report %s, stderr %s", code, reads.Load(), &stdout, &stderr)
			}
			if code == 0 && (report.Comparison == nil || report.Comparison.Action != "None" || report.Policy == nil ||
				report.Policy.UID == "" || report.Connection == nil || report.Connection.UID != report.Comparison.ConnectionUID) {
				t.Fatal("matching report lost the bound comparison")
			}
			if tc.name == "health denied" && (report.Inventory == nil || report.Inventory.FailedReads != 1) {
				t.Fatal("missing failed health read count")
			}
			if strings.Contains(stdout.String(), "\x1b") {
				t.Fatal("color in JSON output")
			}
			checkConfigOutput(t, stdout.String()+stderr.String(), server.URL)
		})
	}
}

func checkConfigOutput(t *testing.T, output, endpoint string) {
	t.Helper()
	for _, private := range []string{
		"PRIVATE_CANARY", "Logged in to OpenBao", "OpenBao matches the spec", "inputDigest", strings.Repeat("a", 64), endpoint,
	} {
		if strings.Contains(output, private) {
			t.Fatal("unapproved content in command output")
		}
	}
}

func (f configFixture) applyCase(name string) {
	status := f.Policy["status"].(map[string]any)
	expired := time.Now().Add(-time.Hour).UTC().Format(time.RFC3339)
	switch name {
	case "pending input":
		status["comparison"].(map[string]any)["unverifiedFields"] = []string{"password"}
	case "different source":
		f.Inventory["sourceClusterID"] = "different"
	case "replaced connection":
		f.Connection["metadata"].(map[string]any)["uid"] = "replacement"
	case "expired":
		f.Inventory["exportedAt"] = expired
	case "future export":
		f.Inventory["exportedAt"] = time.Now().Add(time.Hour).UTC().Format(time.RFC3339)
	case "expired connection":
		f.Connection["status"].(map[string]any)["lastSyncTime"] = expired
	case "expired policy":
		status["lastSyncTime"] = expired
	case "export failure":
		f.Inventory["complete"], f.Inventory["items"], f.Inventory["failedReads"] = false, []any{}, []string{"PRIVATE_CANARY"}
	case "health denied":
		f.Inventory["sourceClusterID"], f.Inventory["complete"] = "", false
		f.Inventory["items"], f.Inventory["failedReads"] = []any{}, []string{"sys/health"}
	case "ambiguous selection":
		f.Inventory["connectionRef"].(map[string]any)["namespace"] = "other"
	case "extra field":
		f.Inventory["details"] = "PRIVATE_CANARY"
	case "database":
		f.Inventory["items"].([]any)[0].(map[string]any)["kind"] = "OpenBaoDatabaseConnection"
	case "cluster connection":
		f.Inventory["connectionRef"].(map[string]any)["kind"] = "ClusterOpenBaoConnection"
	}
}

func TestConfigText(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name string
		code int
		want []string
	}{
		{"compare", 0, []string{"matches at last reported sync", "platform/app-read", "Observe", "None", "sys/policies/acl/app-read"}},
		{"drift", 2, []string{"Observe does not correct drift", "Update", "Differing fields", "policy"}},
		{"pending input", 3, []string{"Unverified fields", "password"}},
		{"export failure", 3, []string{"Incomplete assessment", "failed reads 1"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := loadConfigFixture(t, tc.name)
			f.applyCase(tc.name)
			server, _ := configServer(t, f, "")
			var stdout, stderr bytes.Buffer
			args := []string{
				"config", "adoption", "compare", "--inventory", inventoryFile(t, f.Inventory), "--kubeconfig",
				statusConfig(t, server.URL), "-n", "platform",
			}
			code := Execute(context.Background(), args, &stdout, &stderr)
			checkConfigOutput(t, stdout.String()+stderr.String(), server.URL)
			if code != tc.code {
				t.Fatalf("unexpected result %d", code)
			}
			for _, want := range tc.want {
				if !strings.Contains(stdout.String(), want) {
					t.Errorf("missing %q in %s", want, &stdout)
				}
			}
		})
	}
}

func TestConfigInventoryFileBounds(t *testing.T) {
	t.Parallel()
	raw, err := json.Marshal(loadConfigFixture(t, "compare").Inventory)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "inventory.json")
	raw = append(raw, bytes.Repeat([]byte(" "), 64*1024-len(raw))...)
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := readConfigInventory(path); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "link.json")
	if err := os.Symlink(filepath.Base(path), link); err != nil {
		t.Fatal(err)
	}
	for _, invalid := range []string{link, dir} {
		if _, err := readConfigInventory(invalid); err == nil {
			t.Error("accepted a non-regular inventory path")
		}
	}
	if err := os.WriteFile(path, append(raw, ' '), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := readConfigInventory(path); err == nil {
		t.Fatal("accepted a file larger than 64 KiB")
	}
}

func TestConfigRejectsInvalidInputsBeforeRequests(t *testing.T) {
	t.Parallel()
	f := loadConfigFixture(t, "observe")
	server, reads := configServer(t, f, "")
	config := statusConfig(t, server.URL)
	path := inventoryFile(t, f.Inventory)
	bad := filepath.Join(t.TempDir(), "malformed.json")
	if err := os.WriteFile(bad, []byte(`{"complete":true,"complete":"PRIVATE_CANARY"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	large := inventoryFile(t, strings.Repeat("x", 64*1024))
	link := filepath.Join(t.TempDir(), "link.json")
	if err := os.Symlink(path, link); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{
		{"adoption", "compare"},
		{"adoption", "compare", "--inventory", bad},
		{"adoption", "compare", "--inventory", inventoryFile(t, map[string]any{})},
		{"adoption", "compare", "--inventory", large},
		{"adoption", "compare", "--inventory", link},
		{"adoption", "compare", "--inventory", path, "--max-age", "0s"},
		{"adoption", "compare", "--inventory", path, "--request-timeout", "-1s"},
		{"adoption", "compare", "--inventory", path, "--api-group", "openbao.org"},
		{"adoption", "compare", "--inventory", path, "--output", "yaml"},
		{"adoption", "compare", "--inventory", path, "-n", "other"},
		{"adoption", "compare", "--inventory", path}, // The selected context uses a different namespace.
		{"adoption", "verify", "--inventory", path},
		{"adoption", "verify", "--inventory", path, "--mode", "invalid"},
	} {
		var stdout, stderr bytes.Buffer
		command := append([]string{"config"}, args...)
		command = append(command, "--kubeconfig", config)
		code := Execute(t.Context(), command, &stdout, &stderr)
		if code != 1 || stdout.Len() != 0 || stderr.Len() == 0 || strings.Contains(stderr.String(), "PRIVATE_CANARY") || reads.Load() != 0 {
			t.Fatalf("unexpected input handling for %v, code %d, reads %d", args, code, reads.Load())
		}
	}
}

func TestConfigMaxAgeAndWriteFailure(t *testing.T) {
	t.Parallel()
	for _, output := range []string{"text", "json"} {
		t.Run(output, func(t *testing.T) {
			f := loadConfigFixture(t, "compare")
			args := []string{
				"config",
				"adoption",
				"compare",
				"--inventory",
				inventoryFile(t, f.Inventory),
				"-n",
				"platform",
				"--output",
				output,
			}
			var stdout, stderr bytes.Buffer
			missing := filepath.Join(t.TempDir(), "no-kubeconfig")
			code := Execute(t.Context(), append(args, "--kubeconfig", missing, "--max-age", "5m"), &stdout, &stderr)
			if code != 3 || !strings.Contains(stderr.String(), "inventory_stale") {
				t.Fatalf("max age ignored, code %d, stderr %s", code, &stderr)
			}
			server, _ := configServer(t, f, "")
			stderr.Reset()
			code = Execute(t.Context(), append(args, "--kubeconfig", statusConfig(t, server.URL)), failingWriter{}, &stderr)
			if code != 1 || !strings.Contains(stderr.String(), "output unavailable") {
				t.Fatalf("output failure ignored, code %d, stderr %s", code, &stderr)
			}
		})
	}
}

func TestAdoptionReadStartAppearsOnce(t *testing.T) {
	t.Parallel()
	f := loadConfigFixture(t, "compare")
	f.Policy["status"].(map[string]any)["readStartedAt"] = time.Now().UTC().Add(-2 * time.Minute).Format(time.RFC3339)
	inventory := inventoryFile(t, f.Inventory)
	for _, args := range [][]string{
		{"adoption", "compare", "--inventory", inventory},
		{"adoption", "verify", "--inventory", inventory, "--mode", "Observe"},
	} {
		text := runConfig(t, 0, policyReads(f.Policy, f.Connection, f.Policy), args...)
		if count := strings.Count(text, "Read started"); count != 1 {
			t.Errorf("adoption %s printed Read started %d times, want 1", args[1], count)
		}
	}
}
