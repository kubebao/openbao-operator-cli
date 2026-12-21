package cli

import (
	"errors"
	"fmt"
	"io"

	"github.com/spf13/cobra"

	"github.com/kubebao/openbao-operator-cli/internal/render"
)

// terminal holds presentation settings shared by every command.
type terminal struct {
	plugin  bool
	color   string
	environ []string
}

func (t *terminal) mode() render.ColorMode {
	mode, err := render.ParseColorMode(t.color)
	if err != nil {
		return render.ColorAuto
	}
	return mode
}

func (t *terminal) stdout(command *cobra.Command) *render.Output {
	return render.NewOutput(command.OutOrStdout(), t.mode(), t.environ)
}

func (t *terminal) stderr(command *cobra.Command) *render.Output {
	return render.NewOutput(command.ErrOrStderr(), t.mode(), t.environ)
}

func (t *terminal) addFlags(root *cobra.Command) {
	root.PersistentFlags().StringVar(&t.color, "color", string(render.ColorAuto),
		"Use colour in text output: auto, always, or never; auto honours NO_COLOR")
	_ = root.RegisterFlagCompletionFunc("color", cobra.FixedCompletions([]cobra.Completion{"auto", "always", "never"},
		cobra.ShellCompDirectiveNoFileComp))
	root.PersistentPreRunE = func(command *cobra.Command, _ []string) error {
		if _, err := render.ParseColorMode(t.color); err != nil {
			return err
		}
		if output, _ := command.Flags().GetString("output"); output == "json" {
			t.color = string(render.ColorNever)
		}
		return nil
	}
}

// writeError reports a failure on standard error. Results that already produced a report
// (findings, incomplete evidence) get a short note instead of an error banner.
func (t *terminal) writeError(stderr io.Writer, err error) {
	output := render.NewOutput(stderr, t.mode(), t.environ)
	var result interface{ ExitCode() int }
	if errors.As(err, &result) && result.ExitCode() > 1 {
		_, _ = fmt.Fprintln(output, render.Faint("kubebao: "+err.Error()))
		return
	}
	_, _ = fmt.Fprintln(output, render.Paint(render.Bad, "Error:")+" "+err.Error())
}
