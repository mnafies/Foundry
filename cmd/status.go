package cmd

import (
	"errors"

	"github.com/spf13/cobra"

	"github.com/mnafies/foundry/internal/project"
	"github.com/mnafies/foundry/internal/runtime"
	"github.com/mnafies/foundry/internal/status"
	"github.com/mnafies/foundry/internal/ui"
)

func newStatusCommand() *cobra.Command {
	var asJSON bool

	statusCmd := &cobra.Command{
		Use:   "status",
		Short: "Show where this project stands and whether Foundry can act",
		Long: `Status loads the project runtime and reports identity, state, task counts,
runtime health and the AI engines available on this machine.

A degraded environment is reported, not hidden: the command still renders when
the runtime is broken or no provider is installed.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			root, err := project.DiscoverFromWD()
			if err != nil {
				return err
			}

			validation := runtime.ValidateRuntime(root)

			// A runtime that fails to load is a degraded status, not an error:
			// the operator still needs to see what is wrong and what is
			// available. A missing runtime directory is the exception — there
			// is nothing to report on yet.
			rt, loadErr := runtime.Open(root, runtime.LoadOptions{})
			if loadErr != nil && errors.Is(loadErr, runtime.ErrNotInitialized) {
				return loadErr
			}

			current := status.Build(cmd.Context(), rt, validation, status.Options{})
			if asJSON {
				return writeJSON(cmd, current)
			}

			// Status is informational, like doctor: "not ready" is a finding
			// the operator reads, not a process failure. Scripts consume
			// --json and check the "ready" field.
			ui.NewPrinter(cmd.OutOrStdout()).Status(current)
			return nil
		},
	}

	statusCmd.Flags().BoolVar(&asJSON, "json", false, "emit JSON instead of human-readable output")
	return statusCmd
}
