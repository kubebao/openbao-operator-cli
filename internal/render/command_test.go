package render

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/kubebao/openbao-operator-cli/internal/evidence"
)

func TestLocalCommandPreservesArgumentsWithoutShellEvaluation(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	program := filepath.Join(dir, "argument printer")
	//nolint:gosec // The test-owned argument printer must be executable.
	if err := os.WriteFile(program, []byte("#!/bin/sh\nprintf '%s\\000' \"$KUBECONFIG\" \"$@\"\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	for _, files := range [][]string{{"/tmp/config with ' quotes"}, {"/tmp/first file", "/tmp/second'file"}} {
		target := evidence.Target{Selection: &evidence.Selection{
			Context: "prod ' $(echo evaluated) `echo evaluated`; *", KubeconfigFiles: files,
		}}
		args := []string{"status", "bao", "-n", "security", "--api-group", "kubebao.org"}
		command := LocalCommand(target, program, args...)
		//nolint:gosec // Exercise quoting with test-controlled arguments and a private argument printer.
		process := exec.Command("/bin/sh", "-c", command)
		process.Env = append(os.Environ(), "KUBECONFIG=unrelated")
		output, err := process.Output()
		if err != nil {
			t.Fatalf("execute argument printer: %v: %s", err, command)
		}
		want := append([]string{"unrelated"}, args...)
		want = append(want, "--context", target.Selection.Context)
		if len(files) == 1 {
			want = append(want, "--kubeconfig", files[0])
		} else {
			want[0] = strings.Join(files, string(os.PathListSeparator))
		}
		if got := strings.Split(strings.TrimSuffix(string(output), "\x00"), "\x00"); !reflect.DeepEqual(got, want) {
			t.Fatalf("shell changed arguments: got %q want %q", got, want)
		}
	}
}

func TestLocalSelectionIsExcludedFromJSONAndUnsafeCommands(t *testing.T) {
	t.Parallel()
	target := evidence.Target{Context: "display", Selection: &evidence.Selection{
		Context: "exact", KubeconfigFiles: []string{"/private/config"},
	}}
	data, err := json.Marshal(target)
	if err != nil || strings.Contains(string(data), "private") || strings.Contains(string(data), "exact") {
		t.Fatalf("local selection leaked: %s; %v", data, err)
	}
	for _, context := range []string{"secret=canary", "line\ncontext", strings.Repeat("x", 4097), string([]byte{0xff})} {
		target.Selection.Context = context
		if got := ClusterCommand(target, "status", "bao"); got != "" {
			t.Fatalf("lossy selection produced command: %q", got)
		}
	}
	target.Selection = nil
	if got := ClusterCommand(target, "status", "bao"); got != "" {
		t.Fatalf("offline target produced live command: %q", got)
	}
}

func TestPluginCommandsRoundTripThroughTheShell(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	// Multi-file suggestions invoke env. Expose only that utility and the test's kubectl on PATH.
	env, err := exec.LookPath("env")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(env, filepath.Join(dir, "env")); err != nil {
		t.Fatal(err)
	}
	//nolint:gosec // This private executable prints arguments instead of calling kubectl.
	if err := os.WriteFile(
		filepath.Join(dir, "kubectl"),
		[]byte("#!/bin/sh\nprintf '%s\\000' \"$KUBECONFIG\" \"$@\"\n"),
		0o700,
	); err != nil {
		t.Fatal(err)
	}
	files := []string{"/test/one file", "/test/second'file"}
	target := evidence.Target{
		Namespace: "ns", APIGroup: "openbao.org",
		Selection: &evidence.Selection{Plugin: true, Context: "two ' contexts $(false)", KubeconfigFiles: files},
	}
	bundle := "/test/file name ' with spaces.tar.gz"
	for _, tc := range []struct {
		command string
		want    []string
	}{
		{ClusterCommand(target, "status", "prod"), []string{
			strings.Join(files, string(os.PathListSeparator)), "kubebao", "cluster", "status", "prod",
			"-n", "ns", "--api-group", "openbao.org", "--context", target.Selection.Context,
		}},
		{ConfigCommand(target, "check", "policy/app", "default", "--require", "match"), []string{
			strings.Join(files, string(os.PathListSeparator)), "kubebao", "config", "check", "policy/app", "-n", "ns",
			"--connection", "default", "--require", "match", "--context", target.Selection.Context,
		}},
		{FileCommand(true, "cluster", "doctor", "--bundle", bundle), []string{
			"unrelated", "kubebao", "cluster", "doctor", "--bundle", bundle,
		}},
	} {
		//nolint:gosec // All arguments and the executable come from this test.
		process := exec.Command("/bin/sh", "-c", tc.command)
		process.Env = []string{"PATH=" + dir, "KUBECONFIG=unrelated"}
		output, err := process.CombinedOutput()
		if err != nil {
			t.Fatalf("run plugin command %q: %v: %s", tc.command, err, output)
		}
		if got := strings.Split(strings.TrimSuffix(string(output), "\x00"), "\x00"); !reflect.DeepEqual(got, tc.want) {
			t.Fatalf("shell changed arguments: got %q want %q", got, tc.want)
		}
	}
	if FileCommand(true, "cluster", "doctor", "--bundle", "a\nb") != "" {
		t.Fatal("unsafe local filename entered a command")
	}
}
