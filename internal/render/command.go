package render

import (
	"os"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/kubebao/openbao-operator-cli/internal/evidence"
)

// LocalCommand builds a POSIX shell command from exact process-local connection arguments.
// Offline or sanitized display metadata cannot select a live connection.
func LocalCommand(target evidence.Target, executable string, args ...string) string {
	s := target.Selection
	if s == nil || s.Context == "" || len(s.KubeconfigFiles) == 0 {
		return ""
	}
	parts := []string{executable}
	if executable == "kubebao" {
		parts = invocation(s.Plugin)
	}
	parts = append(parts, args...)
	parts = append(parts, "--context", s.Context)
	if len(s.KubeconfigFiles) == 1 {
		parts = append(parts, "--kubeconfig", s.KubeconfigFiles[0])
	} else {
		parts = append([]string{"env", "KUBECONFIG=" + strings.Join(s.KubeconfigFiles, string(os.PathListSeparator))}, parts...)
	}
	return commandLine(parts)
}

func invocation(plugin bool) []string {
	if plugin {
		return []string{"kubectl", "kubebao"}
	}
	return []string{"kubebao"}
}

// FileCommand quotes a local command that needs no Kubernetes connection.
func FileCommand(plugin bool, args ...string) string {
	return commandLine(append(invocation(plugin), args...))
}

func commandLine(parts []string) string {
	for i, value := range parts {
		if !commandValue(value) {
			return ""
		}
		parts[i] = shellQuote(value)
	}
	return strings.Join(parts, " ")
}

// ClusterCommand retains the selected namespace and API group, including for list.
func ClusterCommand(target evidence.Target, verb string, args ...string) string {
	parts := append([]string{"cluster", verb}, args...)
	if target.Namespace != "" {
		parts = append(parts, "-n", target.Namespace)
	}
	if target.APIGroup != "" {
		parts = append(parts, "--api-group", target.APIGroup)
	}
	return LocalCommand(target, "kubebao", parts...)
}

// ConfigCommand preserves the caller-selected policy binding, if any.
func ConfigCommand(target evidence.Target, verb, resource, connection string, args ...string) string {
	parts := []string{"config", verb, resource, "-n", target.Namespace}
	if connection != "" {
		parts = append(parts, "--connection", connection)
	}
	return LocalCommand(target, "kubebao", append(parts, args...)...)
}

func commandValue(value string) bool {
	return utf8.ValidString(value) && evidence.Clean(value) == value && !strings.ContainsFunc(value, unicode.IsControl)
}

func shellQuote(value string) string {
	if value != "" && !strings.ContainsFunc(value, func(r rune) bool {
		return (r < 'a' || r > 'z') && (r < 'A' || r > 'Z') && (r < '0' || r > '9') && !strings.ContainsRune("_./:=@%+,-", r)
	}) {
		return value
	}
	return "'" + strings.ReplaceAll(value, "'", "'\"'\"'") + "'"
}

// ListAccessHint keeps a denied namespace read distinct from an empty list.
func ListAccessHint(steps []evidence.Step, all bool) string {
	for _, step := range steps {
		if step.Action == "list" && step.Outcome == "denied" {
			if all {
				return "  Select an authorized namespace with -n NAME instead of -A.\n"
			}
			return "  Check the namespace with -n NAME or ask the administrator for list access.\n"
		}
	}
	return ""
}
