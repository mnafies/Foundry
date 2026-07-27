package cmd

import (
	"github.com/spf13/cobra"

	"github.com/mnafies/foundry/internal/doctor"
	"github.com/mnafies/foundry/internal/ui"
)

var doctorCmd = &cobra.Command{
	Use:   "doctor",
	Short: "Inspect the environment Foundry needs to operate",
	Long: `Doctor checks the host for the toolchain Foundry depends on and for the AI
engineers it can put to work, then reports what is ready and what is missing.

Exits non-zero when the environment cannot run Foundry.`,
	Args: cobra.NoArgs,
	RunE: func(cmd *cobra.Command, _ []string) error {
		report := doctor.Run(cmd.Context())
		ui.NewPrinter(cmd.OutOrStdout()).Doctor(report)

		if !report.Ready() {
			// The report already lists the blockers; exit non-zero quietly.
			return ErrReported
		}
		return nil
	},
}

func init() {
	rootCmd.AddCommand(doctorCmd)
}
