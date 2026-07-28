package cmd

import (
	"context"
	"fmt"

	"github.com/spf13/cobra"

	"github.com/mnafies/foundry/internal/generator"
	"github.com/mnafies/foundry/internal/ui"
)

func newInitCommand() *cobra.Command {
	// Both are captured by the command's closure, so nothing here is package
	// state and each constructed command tree is independent.
	var (
		opts   generator.Options
		asJSON bool
	)

	initCmd := &cobra.Command{
		Use:   "init <project-name>",
		Short: "Generate a new project operated by Foundry",
		Long: `Init generates a complete, production-ready project: application code, tests,
documentation, AI operating rules, development tooling, a Git repository and a
Foundry runtime.

The project is assembled and validated in a staging directory first. Only a
project that builds, passes its own tests and validates its runtime is moved to
the destination, so a failed generation never leaves a half-written directory
behind.`,
		Example: `  foundry init SecureLens
  foundry init SecureLens --module github.com/mnafies/securelens
  foundry init SecureLens --dry-run
  foundry init SecureLens --deployment none
  foundry init Notes --stack blank --deployment none`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			opts.Name = args[0]

			result, err := generate(cmd.Context(), opts)
			if err != nil {
				return reportFailure(cmd, asJSON, err)
			}

			if asJSON {
				return writeJSON(cmd, result)
			}

			printer := ui.NewPrinter(cmd.OutOrStdout())
			if result.DryRun {
				printer.GeneratorPlan(result)
			} else {
				printer.GeneratorResult(result)
			}
			return nil
		},
	}

	flags := initCmd.Flags()
	flags.StringVar(&opts.Directory, "directory", "", "where to create the project (default: ./<project-name>)")
	flags.StringVar(&opts.Module, "module", "", "Go module path (default: example.com/<slug>)")
	flags.StringVar(&opts.Description, "description", "", "one-line product description")
	flags.StringVar(&opts.Stack, "stack", string(generator.DefaultStack), "project stack: go-api or blank")
	flags.StringVar(&opts.Deployment, "deployment", string(generator.DefaultDeployment), "deployment: docker-compose or none")
	flags.StringVar(&opts.Provider, "provider", string(generator.DefaultProvider), "AI provider: auto, claude, codex, gemini or none")
	flags.StringVar(&opts.Orchestrator, "orchestrator", string(generator.DefaultOrchestrator), "orchestrator: orch or none")
	flags.BoolVar(&opts.NonInteractive, "non-interactive", false, "fail instead of asking anything")
	flags.BoolVar(&opts.DryRun, "dry-run", false, "plan the generation without writing anything")
	flags.BoolVar(&opts.Force, "force", false, "generate into a non-empty directory, backing up replaced files")
	flags.BoolVar(&opts.NoGit, "no-git", false, "skip Git initialization (reserved for a future release)")
	flags.BoolVar(&opts.NoOrganization, "no-organization", false, "skip creating the AI organization")
	flags.BoolVar(&opts.WithOrch, "with-orch", false, "wire the ORCH execution backend into the project")
	flags.BoolVar(&opts.OrchAllowUnavailable, "orch-allow-unavailable", false, "record a degraded ORCH integration when ORCH is not installed")
	flags.BoolVar(&asJSON, "json", false, "emit JSON instead of human-readable output")

	return initCmd
}

// generate dispatches to the generator: the command decides between planning
// and generating, and does nothing else.
func generate(ctx context.Context, opts generator.Options) (generator.Result, error) {
	if opts.DryRun {
		return generator.Plan(ctx, opts)
	}
	return generator.Generate(ctx, opts)
}

// reportFailure renders a failure. In JSON mode it emits a structured document
// with a stable error code; otherwise the error takes the normal CLI path.
func reportFailure(cmd *cobra.Command, asJSON bool, err error) error {
	if !asJSON {
		return err
	}
	if writeErr := writeJSON(cmd, generator.NewError(err)); writeErr != nil {
		return fmt.Errorf("%w (while reporting: %w)", err, writeErr)
	}
	return ErrReported
}
