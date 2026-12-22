package cli

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"syscall"
	"time"

	"github.com/spf13/cobra"

	"github.com/kubebao/openbao-operator-client/adapter"
	"github.com/kubebao/openbao-operator-client/diagnose"
	"github.com/kubebao/openbao-operator-client/evidence"

	"github.com/kubebao/openbao-operator-cli/internal/buildinfo"
	"github.com/kubebao/openbao-operator-cli/internal/collect"
	local "github.com/kubebao/openbao-operator-cli/internal/evidence"
)

const defaultMaxAge = 30 * time.Minute

func newConfigCommand(info buildinfo.Info, term *terminal) *cobra.Command {
	config := commandGroup("config", "Inspect namespaced OpenBao policies and connections (read-only)")
	config.Long = "Read OpenBaoPolicy and OpenBaoConnection reports from config.kubebao.org/v1alpha1.\n" +
		"Use Git to change the applied configuration. No lifecycle API or direct OpenBao access is required."
	config.Example = "  kubebao config list policies -n platform-config\n" +
		"  kubebao config status policy/payments-read -n platform-config\n" +
		"  kubebao config check policy/payments-read --connection default -n platform-config --require match"
	adoption := commandGroup("adoption", "Compare a selected policy export or verify a GitOps handoff")
	adoption.AddCommand(newConfigAssessment(info, term, false), newConfigAssessment(info, term, true))
	config.AddCommand(newConfigList(info, term), newConfigRead(info, term, false), newConfigRead(info, term, true),
		newConfigCheck(info, term), adoption)
	return config
}

func newConfigAssessment(info buildinfo.Info, term *terminal, verify bool) *cobra.Command {
	access := term.access(info)
	var path, output, mode string
	options := diagnose.ConfigOptions{MaxAge: defaultMaxAge}
	var verbose bool
	command := &cobra.Command{
		Use: "compare --inventory FILE", Short: "Inspect the reported comparison for one applied OpenBaoPolicy",
		Long: "Read one OpenBaoPolicy and its namespaced OpenBaoConnection through config.kubebao.org/v1alpha1.\n" +
			"Enforce requires verified establishment. A comparison cannot authorize a write, preview Git edits,\n" +
			"confirm writer retirement or test application access.",
		Example: "  kubebao config adoption compare --inventory app-read-export/inventory.json -n platform-config",
		Args:    cobra.NoArgs,
		RunE: func(command *cobra.Command, _ []string) error {
			if output != "text" && output != "json" {
				return errors.New("output must be text or json")
			}
			if access.RequestTimeout <= 0 || options.MaxAge <= 0 {
				return errors.New("--max-age and --request-timeout must be positive")
			}
			options.ExpectedMode = evidence.DriftPolicy(mode)
			if verify && options.ExpectedMode != evidence.Observe && options.ExpectedMode != evidence.Enforce {
				return errors.New("--mode must be Observe or Enforce")
			}
			snapshot, assessment, err := assessAdoption(command.Context(), access, path, &options)
			if err != nil {
				return err
			}
			report := adoptionReport(commandName(command), snapshot, options, assessment)
			return writeConfig(term.stdout(command), output, report, verbose)
		},
	}
	flags := command.Flags()
	if verify {
		command.Use = "verify --inventory FILE --mode Observe|Enforce"
		command.Short = "Verify a matching policy in the requested effective mode"
		command.Example = "  kubebao config adoption verify --inventory app-read-export/inventory.json -n platform-config --mode Enforce"
		flags.StringVar(&mode, "mode", "", "Required effective drift policy: Observe or Enforce")
		_ = command.RegisterFlagCompletionFunc("mode", cobra.FixedCompletions([]cobra.Completion{"Observe", "Enforce"},
			cobra.ShellCompDirectiveNoFileComp))
	}
	addAccessFlags(command, &access)
	flags.StringVar(&path, "inventory", "", "Selected policy inventory JSON file from openbao-config export")
	flags.DurationVar(&options.MaxAge, "max-age", options.MaxAge, "Maximum age of the export and both operator syncs")
	flags.StringVarP(&output, "output", "o", "text", "Output format: text or json")
	flags.BoolVarP(&verbose, "verbose", "v", false, "Include read scopes, generation acknowledgements, and UIDs")
	completeOutput(command)
	return command
}

// Validate the local export before loading credentials. AssessConfig checks
// the age again after collection, including time spent waiting for the API.
func assessAdoption(ctx context.Context, access collect.Options, path string, options *diagnose.ConfigOptions) (
	collect.ConfigSnapshot, diagnose.ConfigAssessment, error,
) {
	started := time.Now().UTC()
	inventory, err := readConfigInventory(path)
	options.ReferenceTime = time.Now().UTC()
	s := collect.ConfigSnapshot{
		Kind: collect.Policy, StartedAt: started, CompletedAt: options.ReferenceTime, ResultCode: "completed",
		ConnectionName: inventory.ConnectionName, Input: diagnose.ConfigInput{Inventory: inventory},
		Target: local.Target{
			APIGroup: collect.ConfigGroup, APIVersion: string(adapter.ConfigV1Alpha1),
			Context: local.Clean(access.Context), Namespace: local.Clean(access.Namespace),
		},
	}
	var unsupported *adapter.ProjectionError
	if errors.As(err, &unsupported) && unsupported.Code == adapter.CodeUnsupportedContract {
		return s, diagnose.ConfigAssessment{State: diagnose.ConfigUnknown, Reason: "inventory_unsupported"}, nil
	}
	if err != nil {
		return s, diagnose.ConfigAssessment{}, err
	}
	if item, ok := inventory.SelectedPolicy(); ok {
		s.Target.Name, s.Target.Namespace = item.Name, item.Namespace
	}
	item, reason := diagnose.SelectConfigPolicy(inventory, *options)
	if reason != "" {
		return s, diagnose.ConfigAssessment{State: diagnose.ConfigUnknown, Reason: reason}, nil
	}
	access.Name = item.Name
	if access.Namespace != "" && access.Namespace != item.Namespace {
		return s, diagnose.ConfigAssessment{}, errors.New("selected Kubernetes namespace must match the inventory item")
	}
	client, err := collect.NewConfigClient(access, collect.Policy, inventory.ConnectionName)
	if err != nil {
		return s, diagnose.ConfigAssessment{}, err
	}
	if client.Namespace() != item.Namespace {
		return s, diagnose.ConfigAssessment{}, errors.New("selected Kubernetes namespace must match the inventory item")
	}
	s = client.Collect(ctx, false)
	s.Input.Inventory = inventory
	options.ReferenceTime = s.CompletedAt
	if s.Reason == "connection_name_mismatch" || s.Reason == "policy_invalid" {
		return s, diagnose.ConfigAssessment{State: diagnose.ConfigUnknown, Reason: s.Reason}, nil
	}
	return s, diagnose.AssessConfig(s.Input, *options), nil
}

func readConfigInventory(path string) (evidence.ConfigInventory, error) {
	const maxBytes = 64 * 1024
	if path == "" {
		return evidence.ConfigInventory{}, errors.New("--inventory must name a selected policy inventory")
	}
	root, err := os.OpenRoot(filepath.Dir(path))
	if err != nil {
		return evidence.ConfigInventory{}, errors.New("cannot open inventory directory")
	}
	defer func() { _ = root.Close() }()
	// Root.OpenFile can resolve a relative link within the directory. Require
	// the named entry and the opened file to identify the same regular file.
	name := filepath.Base(path)
	entry, err := root.Lstat(name)
	if err != nil || !entry.Mode().IsRegular() || entry.Size() > maxBytes {
		return evidence.ConfigInventory{}, errors.New("inventory must be a regular file of at most 64 KiB")
	}
	file, err := root.OpenFile(name, os.O_RDONLY|syscall.O_NONBLOCK|syscall.O_NOFOLLOW, 0)
	if err != nil {
		return evidence.ConfigInventory{}, errors.New("cannot open inventory file")
	}
	defer func() { _ = file.Close() }()
	info, err := file.Stat()
	if err != nil || !os.SameFile(entry, info) || !info.Mode().IsRegular() || info.Size() > maxBytes {
		return evidence.ConfigInventory{}, errors.New("inventory must be a regular file of at most 64 KiB")
	}
	raw, err := io.ReadAll(io.LimitReader(file, maxBytes+1))
	if err != nil || len(raw) > maxBytes {
		return evidence.ConfigInventory{}, errors.New("cannot read bounded inventory")
	}
	limits := adapter.DefaultProjectionLimits()
	limits.MaxBytes = maxBytes
	return adapter.ProjectConfigInventory(raw, limits)
}
