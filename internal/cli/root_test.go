package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/kubebao/openbao-operator-cli/internal/buildinfo"
)

func TestCommandOutputAndExitCodes(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name string
		args []string
		code int
	}{
		{"root help", nil, 0},
		{"help flag", []string{"--help"}, 0},
		{"version flag", []string{"--version"}, 0},
		{"version command", []string{"version"}, 0},
		{"unknown command", []string{"unknown-command"}, 1},
		{"unknown flag", []string{"version", "--unknown"}, 1},
		{"extra argument", []string{"version", "prod"}, 1},
		{"invalid output", []string{"version", "--output", "yaml"}, 1},
		{"invalid color", []string{"version", "--color", "sometimes"}, 1},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			var stdout, stderr bytes.Buffer
			if code := Execute(context.Background(), tc.args, &stdout, &stderr); code != tc.code {
				t.Fatalf("exit code = %d, want %d; stderr: %s", code, tc.code, &stderr)
			}
			if tc.code == 0 {
				if stdout.Len() == 0 || stderr.Len() != 0 {
					t.Fatalf("successful command: stdout = %q, stderr = %q", &stdout, &stderr)
				}
			} else if stdout.Len() != 0 || strings.Count(stderr.String(), "Error:") != 1 {
				t.Fatalf("failed command: stdout = %q, stderr = %q", &stdout, &stderr)
			}
		})
	}
}

func TestVersionJSONContract(t *testing.T) {
	t.Parallel()
	info := buildinfo.Info{Version: "v0.1.0", Commit: "0123abcd", GoVersion: "go1.27.3", OS: "linux", Arch: "arm64"}
	command := newCommand(info, &terminal{color: "auto"})
	var stdout, stderr bytes.Buffer
	command.SetOut(&stdout)
	command.SetErr(&stderr)
	command.SetArgs([]string{"version", "--output", "json"})
	if err := command.ExecuteContext(context.Background()); err != nil {
		t.Fatal(err)
	}
	var result map[string]string
	if err := json.Unmarshal(stdout.Bytes(), &result); err != nil {
		t.Fatalf("invalid JSON: %v; output: %s", err, &stdout)
	}
	want := map[string]string{
		"schemaVersion": "v1", "version": info.Version, "commit": info.Commit,
		"goVersion": info.GoVersion, "os": info.OS, "arch": info.Arch,
	}
	if len(result) != len(want) || stderr.Len() != 0 {
		t.Fatalf("unexpected version output: %v; stderr: %s", result, &stderr)
	}
	for key, value := range want {
		if result[key] != value {
			t.Errorf("%s = %q, want %q", key, result[key], value)
		}
	}
}

func TestPluginInvocation(t *testing.T) {
	t.Parallel()
	for _, args := range [][]string{
		{"--help"},
		{"cluster", "status", "--help"},
		{"cluster", "doctor", "--help"},
		{"cluster", "restart", "--help"},
		{"config", "adoption", "compare", "--help"},
		{"config", "adoption", "verify", "--help"},
	} {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			t.Parallel()
			var stdout, stderr bytes.Buffer
			code := execute(context.Background(), "/plugins/kubectl-kubebao", args, &stdout, &stderr)
			if code != 0 || stderr.Len() != 0 || !strings.Contains(stdout.String(), "kubectl kubebao") {
				t.Fatalf("exit code = %d; stdout = %q; stderr = %q", code, &stdout, &stderr)
			}
		})
	}
	var standalone, plugin, stderr bytes.Buffer
	args := []string{"version", "--output", "json"}
	if execute(context.Background(), "kubebao", args, &standalone, &stderr) != 0 ||
		execute(context.Background(), "kubectl-kubebao", args, &plugin, &stderr) != 0 ||
		standalone.String() != plugin.String() || stderr.Len() != 0 {
		t.Fatalf("standalone = %q; plugin = %q; stderr = %q", &standalone, &plugin, &stderr)
	}
}

type failingWriter struct{}

func (failingWriter) Write([]byte) (int, error) {
	return 0, errors.New("output unavailable")
}

func TestVersionOutputFailure(t *testing.T) {
	t.Parallel()
	for _, format := range []string{"text", "json"} {
		t.Run(format, func(t *testing.T) {
			t.Parallel()
			var stderr bytes.Buffer
			code := Execute(context.Background(), []string{"version", "--output", format}, failingWriter{}, &stderr)
			if code != 1 || !strings.Contains(stderr.String(), "write version: output unavailable") {
				t.Fatalf("exit code = %d; stderr: %s", code, &stderr)
			}
		})
	}
}

func TestRootAndGroupHelpNeverLoadKubeconfig(t *testing.T) {
	t.Setenv("KUBECONFIG", "/missing/no-kubeconfig")
	for _, executable := range []string{"kubebao", "kubectl-kubebao"} {
		prefix := strings.ReplaceAll(executable, "-", " ")
		for _, args := range [][]string{{}, {"cluster"}, {"config"}, {"config", "adoption"}, {"cluster", "maintenance"}} {
			var out, errOut bytes.Buffer
			code := execute(t.Context(), executable, args, &out, &errOut)
			help := out.String()
			if code != 0 || errOut.Len() > 0 || !strings.Contains(help, "Usage:\n  "+prefix) {
				t.Fatalf("help for %s %v returned %d: %s %s", executable, args, code, help, &errOut)
			}
			if len(args) == 0 && (!strings.Contains(help, prefix+" cluster status prod") ||
				!strings.Contains(help, prefix+" config status policy/")) {
				t.Fatalf("missing operator examples: %s", help)
			}
			if len(args) == 1 && args[0] == "cluster" && !strings.Contains(help, "Controls that change cluster state:") {
				t.Fatalf("missing control boundary: %s", help)
			}
		}
	}
}

func TestOldPathsAndAmbiguousScopesAreRejectedLocally(t *testing.T) {
	t.Setenv("KUBECONFIG", "/missing/no-kubeconfig")
	for _, args := range [][]string{
		{"status", "name"},
		{"list"},
		{"ls"},
		{"doctor", "name"},
		{"support-bundle", "name"},
		{"restart", "name"},
		{"maintenance", "enable", "name"},
		{"pause", "name"},
		{"resume", "name"},
		{"observe"},
		{"config", "plan"},
		{"config", "adoption", "plan"},
		{"cluster", "list", "-A", "-n", "security"},
		{"cluster", "status", "name", "--watch-interval", "1s"},
		{"cluster", "status", "name", "--poll-interval", "1s"},
		{"cluster", "check", "name"},
		{"cluster", "check", "name", "--require", "match"},
		{"cluster", "check", "name", "--require", "available", "--watch"},
		{"cluster", "check", "name", "--require", "available", "--wait-timeout", "1s"},
		{"cluster", "check", "name", "--require", "available", "--wait", "--poll-interval", "1ms"},
		{"config", "verify"},
		{"config", "list", "policies", "-A", "-n", "security"},
		{"config", "list", "databases"},
		{"config", "status", "database/db"},
		{"config", "status", "policy/../../secret"},
		{"config", "status", "policy/NAME"},
		{"config", "status", "connection/default", "--connection", "default"},
		{"config", "status", "policy/test", "--connection="},
		{"config", "status", "policy/test", "--wait"},
		{"config", "status", "policy/test", "--api-group", "openbao.org"},
		{"config", "doctor", "policy/test", "--dependents"},
		{"config", "doctor", "connection/default", "--watch"},
		{"config", "doctor", "connection/default", "--fail-on", "fatal"},
		{"config", "check", "policy/test", "--require", "match"},
		{"config", "check", "policy/test", "--connection", "default", "--require", "available"},
		{"config", "check", "policy/test", "--connection", "default", "--require", "match", "--max-age", "0s"},
		{"config", "check", "policy/test", "--connection", "default", "--require", "match", "--inventory", "unused"},
		{"config", "check", "connection/default", "--require", "match"},
	} {
		var out, errOut bytes.Buffer
		if code := Execute(t.Context(), args, &out, &errOut); code != 1 || out.Len() != 0 || errOut.Len() == 0 ||
			strings.Contains(errOut.String(), "kubeconfig") {
			t.Fatalf("expected local rejection for %v, got %d: %s %s", args, code, &out, &errOut)
		}
	}
}

func TestFirstCommandHints(t *testing.T) {
	t.Setenv("KUBECONFIG", "/missing/no-kubeconfig")
	for _, exe := range []string{"kubebao", "kubectl-kubebao"} {
		prefix := strings.ReplaceAll(exe, "-", " ")
		for _, tc := range []struct{ args, want string }{
			{"status", prefix + " cluster status --help"},
			{"help status", prefix + " config status --help"},
			{"status prod -n team", prefix + " cluster status --help"},
			{"config list -n team", prefix + " config list policies -n NAME"},
			{"cluster statsu", prefix + " cluster status --help"},
			{"config statsu -n team", prefix + " config status --help"},
			{"cluster status prod --require available", prefix + " cluster status --help"},
			{"cluster list", "--kubeconfig FILE"},
		} {
			var out, stderr bytes.Buffer
			code := execute(t.Context(), exe, strings.Fields(tc.args), &out, &stderr)
			if code != 1 || out.Len() != 0 || !strings.Contains(stderr.String(), tc.want) {
				t.Errorf("%s %s: exit %d, want %q, got %s %s", exe, tc.args, code, tc.want, &stderr, &out)
			}
		}
	}
}
