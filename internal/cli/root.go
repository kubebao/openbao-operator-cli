// Package cli implements kubebao commands and process result handling.
package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"

	"github.com/kubebao/openbao-operator-cli/internal/buildinfo"
)

// Execute writes command output and returns a process exit code.
func Execute(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	return execute(ctx, os.Args[0], args, stdout, stderr)
}

func execute(ctx context.Context, executable string, args []string, stdout, stderr io.Writer) int {
	term := &terminal{environ: os.Environ(), plugin: filepath.Base(executable) == "kubectl-kubebao"}
	command := newCommand(buildinfo.Current(), term)
	command.SetArgs(args)
	command.SetOut(stdout)
	command.SetErr(stderr)
	if err := command.ExecuteContext(ctx); err != nil {
		term.writeError(stderr, err)
		var result interface{ ExitCode() int }
		if errors.As(err, &result) {
			return result.ExitCode()
		}
		return 1
	}
	return 0
}

const (
	groupInspect = "inspect"
	groupControl = "control"
)

func newCommand(info buildinfo.Info, term *terminal) *cobra.Command {
	root := &cobra.Command{
		Use:   "kubebao",
		Short: "Inspect OpenBao clusters and configuration through Kubernetes",
		Long: "Use cluster for OpenBao lifecycle operations and config for applied configuration.\n" +
			"Each group works independently. Only the cluster controls change Kubernetes state.\n" +
			"kubebao never reads Secrets or connects directly to OpenBao.",
		Example: "  kubebao cluster status prod -n security\n" +
			"  kubebao config status policy/payments-read -n payments",
		Version:       info.String(),
		Args:          cobra.NoArgs,
		SilenceErrors: true,
		SilenceUsage:  true,
		RunE: func(command *cobra.Command, _ []string) error {
			return command.Help()
		},
	}
	root.SetVersionTemplate("{{.Version}}\n")
	// Subcommands use -v for --verbose, so --version has no shorthand.
	root.Flags().Bool("version", false, "Print the kubebao version")
	root.SetFlagErrorFunc(func(command *cobra.Command, err error) error {
		if command == command.Root() && strings.Contains(err.Error(), "'v' in -v") {
			return fmt.Errorf("%w; use --version for the version, or -v after a command for verbose output", err)
		}
		return err
	})
	term.addFlags(root)
	root.AddCommand(newClusterCommand(info, term), newConfigCommand(info, term), newVersionCommand(info))
	if term.plugin {
		root.Annotations = map[string]string{cobra.CommandDisplayNameAnnotation: "kubectl kubebao"}
		pluginExamples(root)
	}
	return root
}

func pluginExamples(command *cobra.Command) {
	command.Example = strings.ReplaceAll(command.Example, "  kubebao ", "  kubectl kubebao ")
	for _, child := range command.Commands() {
		pluginExamples(child)
	}
}

func commandGroup(name, summary string) *cobra.Command {
	return &cobra.Command{
		Use: name, Short: summary, Args: cobra.NoArgs,
		RunE: func(command *cobra.Command, _ []string) error { return command.Help() },
	}
}

func newClusterCommand(info buildinfo.Info, term *terminal) *cobra.Command {
	cluster := commandGroup("cluster", "Inspect OpenBao clusters and submit guarded lifecycle changes")
	cluster.Long = "Read OpenBaoCluster status, verify a requirement, or diagnose a live cluster or support bundle.\n" +
		"Controls update one field on the selected cluster. A lifecycle pause does not stop config enforcement."
	cluster.Example = "  kubebao cluster list -n security\n" +
		"  kubebao cluster status prod -n security\n" +
		"  kubebao cluster doctor prod -n security\n" +
		"  kubebao cluster check prod -n security --require available"
	cluster.AddGroup(
		&cobra.Group{ID: groupInspect, Title: "Read-only commands:"},
		&cobra.Group{ID: groupControl, Title: "Controls that change cluster state:"},
	)
	for _, command := range []*cobra.Command{
		newListCommand(info, term), newStatusCommand(info, term), newDoctorCommand(info, term), newClusterCheck(info, term),
		newBundleCommand(info, term), newObserveCommand(info, term),
	} {
		command.GroupID = groupInspect
		cluster.AddCommand(command)
	}
	for _, command := range []*cobra.Command{
		newPauseCommand(info, term, true), newPauseCommand(info, term, false), newMaintenanceCommand(info, term),
		newRestartCommand(info, term),
	} {
		command.GroupID = groupControl
		cluster.AddCommand(command)
	}
	return cluster
}

func newVersionCommand(info buildinfo.Info) *cobra.Command {
	output := "text"
	command := &cobra.Command{
		Use:   "version",
		Short: "Print CLI build information without cluster access",
		Args:  cobra.NoArgs,
		RunE: func(command *cobra.Command, _ []string) error {
			var err error
			switch output {
			case "text":
				_, err = fmt.Fprintln(command.OutOrStdout(), info.String())
			case "json":
				err = json.NewEncoder(command.OutOrStdout()).Encode(struct {
					SchemaVersion string `json:"schemaVersion"`
					buildinfo.Info
				}{SchemaVersion: "v1", Info: info})
			default:
				return fmt.Errorf("unsupported output format %q: use text or json", output)
			}
			if err != nil {
				return fmt.Errorf("write version: %w", err)
			}
			return nil
		},
	}
	command.Flags().StringVarP(&output, "output", "o", output, "Output format: text or json")
	completeOutput(command)
	return command
}
