package cmd

import (
	"github.com/spf13/cobra"

	"github.com/mnafies/foundry/internal/project"
	"github.com/mnafies/foundry/internal/runtime"
	"github.com/mnafies/foundry/internal/ui"
)

func newRuntimeCommand() *cobra.Command {
	runtimeCmd := &cobra.Command{
		Use:   "runtime",
		Short: "Manage the project-local Foundry runtime",
		Long: `The Foundry runtime is the .foundry directory inside a repository: project
identity, state, constitution, context and memory.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return cmd.Help()
		},
	}
	runtimeCmd.AddCommand(newRuntimeInitCommand(), newRuntimeValidateCommand())
	return runtimeCmd
}

func newRuntimeInitCommand() *cobra.Command {
	var force bool

	initCmd := &cobra.Command{
		Use:   "init",
		Short: "Create the .foundry runtime inside this repository",
		Long: `Init creates the Foundry runtime directory in the repository containing the
working directory.

It is idempotent and never overwrites files you have edited. With --force it
regenerates Foundry-managed defaults, taking a timestamped backup of every
non-empty file it replaces. The project identity is preserved either way.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			root, err := project.DiscoverFromWD()
			if err != nil {
				return err
			}

			result, err := runtime.Init(cmd.Context(), root, runtime.Options{Force: force})
			if err != nil {
				return err
			}

			ui.NewPrinter(cmd.OutOrStdout()).RuntimeInit(result)
			return nil
		},
	}
	initCmd.Flags().BoolVar(&force, "force", false,
		"regenerate Foundry-managed defaults, backing up replaced files")
	return initCmd
}

func newRuntimeValidateCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "validate",
		Short: "Check that the .foundry runtime is complete and well formed",
		Long: `Validate inspects every runtime document: schema versions, required files,
configured paths, project identity, state counts and memory integrity.

It exits non-zero when the runtime is invalid.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			root, err := project.DiscoverFromWD()
			if err != nil {
				return err
			}

			report := runtime.ValidateRuntime(root)
			ui.NewPrinter(cmd.OutOrStdout()).RuntimeValidation(report)

			if !report.Valid() {
				return ErrReported
			}
			return nil
		},
	}
}
