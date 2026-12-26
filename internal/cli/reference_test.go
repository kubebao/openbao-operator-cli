package cli

import (
	"flag"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"

	"github.com/kubebao/openbao-operator-cli/internal/buildinfo"
)

var referenceOutput = flag.String("reference-output", "", "Write the Markdown command reference to this file")

// Build both trees without loading kubeconfig, running a command or invoking completion.
func TestCommandReference(t *testing.T) {
	standalone := commandReference(false)
	plugin := strings.ReplaceAll(commandReference(true), "kubectl kubebao", "kubebao")
	if plugin != standalone {
		t.Fatal("standalone and plugin command syntax or defaults differ")
	}
	if *referenceOutput == "" {
		return
	}
	const intro = "# Command reference\n\n" +
		"Use `kubebao` or replace it with `kubectl kubebao`. Pass flags after the command.\n" +
		"Brackets mark optional arguments. A vertical bar separates choices. An em dash means no fixed value.\n" +
		"See [first steps](README.md), [output and exit codes](output.md) and [cluster controls](controls.md)\n" +
		"before submitting a change.\n\n" +
		"<!-- Generated from the command tree by make generate-reference. -->\n"
	if err := os.WriteFile(*referenceOutput, []byte(intro+standalone), 0o600); err != nil {
		t.Fatal(err)
	}
}

func commandReference(plugin bool) string {
	root := newCommand(buildinfo.Info{}, &terminal{plugin: plugin})
	root.InitDefaultCompletionCmd()
	var b strings.Builder
	writeReference(&b, root)
	return b.String()
}

func writeReference(b *strings.Builder, cmd *cobra.Command) {
	cmd.InitDefaultHelpFlag()
	// Cobra merges inherited options into Flags when preparing usage.
	cmd.InheritedFlags()
	fmt.Fprintf(b, "\n## %s\n\n%s\n\n", cmd.CommandPath(), cmd.Short)
	fmt.Fprintf(b, "```text\n%s\n```\n\n", cmd.UseLine())
	if len(cmd.Aliases) > 0 {
		fmt.Fprintf(b, "Also accepts %s.\n\n", strings.Join(cmd.Aliases, ", "))
	}
	b.WriteString("| Flag | Type | Default | Description |\n| --- | --- | --- | --- |\n")
	cmd.Flags().VisitAll(func(f *pflag.Flag) {
		if f.Hidden || f.Deprecated != "" {
			return
		}
		name := "`--" + f.Name + "`"
		if f.Shorthand != "" && f.ShorthandDeprecated == "" {
			name += ", `-" + f.Shorthand + "`"
		}
		value := "—"
		if f.DefValue != "" {
			value = "`" + f.DefValue + "`"
		}
		usage := strings.NewReplacer("|", "\\|", "\n", " ").Replace(f.Usage)
		fmt.Fprintf(b, "| %s | %s | %s | %s |\n", name, f.Value.Type(), value, usage)
	})
	for _, child := range cmd.Commands() {
		if !child.Hidden && child.Deprecated == "" {
			writeReference(b, child)
		}
	}
}
