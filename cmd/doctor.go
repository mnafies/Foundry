package cmd

import (
	"github.com/spf13/cobra"

	"github.com/mnafies/foundry/internal/doctor"
	"github.com/mnafies/foundry/internal/ui"
)

func newDoctorCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "doctor",
		Short: "Inspect the environment Foundry needs to operate",
		Long: `Doctor checks the host for the toolchain Foundry depends on and for the AI
engineers it can put to work, then reports what is installed and what is not.

A missing tool is a normal finding, not a failure: doctor exits zero unless it
hits an unexpected internal error.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			report := doctor.Run(cmd.Context(), nil)
			ui.NewPrinter(cmd.OutOrStdout()).Doctor(report)
			return nil
		},
	}
}
