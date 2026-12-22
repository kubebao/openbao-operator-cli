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
			"  kubebao config status policy/payments-read -n platform-config",
		Version:       info.String(),
		Args:          groupArgs,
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
		if command.HasSubCommands() {
			return groupError(command, command.Flags().Args())
		}
		return fmt.Errorf("%w. Run %s --help for valid flags", err, command.CommandPath())
	})
	term.addFlags(root)
	root.AddCommand(newClusterCommand(info, term), newConfigCommand(info, term), newVersionCommand(info))
	if term.plugin {
		root.Annotations = map[string]string{cobra.CommandDisplayNameAnnotation: "kubectl kubebao"}
		pluginExamples(root)
	}
	root.InitDefaultHelpCmd()
	for _, child := range root.Commands() {
		if child.Name() == "help" {
			child.Args = func(c *cobra.Command, args []string) error {
				selected, rest, err := c.Root().Find(args)
				if err != nil {
					return err
				}
				return groupArgs(selected, rest)
			}
		}
	}
	return root
}

func groupArgs(command *cobra.Command, args []string) error {
	if len(args) == 0 {
		return nil
	}
	return groupError(command, args)
}

// Never infer a target, run a corrected command or echo unparsed flags.
func groupError(command *cobra.Command, args []string) error {
	path := command.CommandPath()
	if commandName(command) == "config list" {
		return fmt.Errorf("select a kind. Run %s policies -n NAME or %s connections -n NAME", path, path)
	}
	if len(args) > 0 {
		verb := args[0]
		if command == command.Root() {
			switch verb {
			case "status", "doctor", "check", "list":
				return fmt.Errorf("select a group. Run %s cluster %s --help or %s config %s --help", path, verb, path, verb)
			}
		}
		command.SuggestionsMinimumDistance = 2
		if len(verb) < 64 {
			if names := command.SuggestionsFor(verb); len(names) != 0 {
				return fmt.Errorf("unknown command. Run %s %s --help", path, names[0])
			}
		}
	}
	return fmt.Errorf("select a command before its flags. Run %s --help", path)
}

func pluginExamples(command *cobra.Command) {
	command.Example = strings.ReplaceAll(command.Example, "  kubebao ", "  kubectl kubebao ")
	for _, child := range command.Commands() {
		pluginExamples(child)
	}
}

func commandGroup(name, summary string) *cobra.Command {
	return &cobra.Command{
		Use: name, Short: summary, Args: groupArgs,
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
