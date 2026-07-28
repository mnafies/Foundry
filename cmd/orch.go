package cmd

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/mnafies/foundry/internal/orchsync"
	"github.com/mnafies/foundry/internal/project"
	"github.com/mnafies/foundry/internal/ui"
)

// orchResultVersion is the schema version of the orch commands' JSON output.
const orchResultVersion = 1

func newOrchCommand() *cobra.Command {
	orchCmd := &cobra.Command{
		Use:   "orch",
		Short: "Manage the ORCH execution backend",
		Long: `ORCH is the execution backend Foundry drives. The Foundry organization is
authoritative: synchronization runs one way, Foundry to ORCH, and changes made
inside ORCH are reported as drift rather than imported.

Foundry does not run tasks or invoke providers in this release. It establishes
and maintains the execution structure the organization implies.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error { return cmd.Help() },
	}

	orchCmd.AddCommand(
		newOrchInitCommand(),
		newOrchPlanCommand(),
		newOrchSyncCommand(),
		newOrchDiffCommand(),
		newOrchStatusCommand(),
		newOrchValidateCommand(),
		newOrchAgentsCommand(),
		newOrchTeamsCommand(),
	)
	return orchCmd
}

// orchService builds the integration service for the project containing the
// working directory. Every orch command starts here and none of them talks to
// ORCH itself.
func orchService() (*orchsync.Service, error) {
	root, err := project.DiscoverFromWD()
	if err != nil {
		return nil, err
	}
	return orchsync.NewService(root, orchsync.Options{}), nil
}

func newOrchInitCommand() *cobra.Command {
	var (
		opts   orchsync.InitOptions
		asJSON bool
	)

	initCmd := &cobra.Command{
		Use:   "init",
		Short: "Wire ORCH into this project",
		Long: `Init records the ORCH integration under .foundry/integrations/orch and
prepares the ORCH workspace when one does not already exist.

An existing ORCH workspace is never re-initialized or destroyed. Nothing is
synchronized here: run "foundry orch plan" next.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			service, err := orchService()
			if err != nil {
				return orchFailure(cmd, asJSON, err)
			}

			result, err := service.Init(cmd.Context(), opts)
			if err != nil {
				return orchFailure(cmd, asJSON, err)
			}

			if asJSON {
				return writeJSON(cmd, orchEnvelope("success", map[string]any{
					"integration":  result.State,
					"capabilities": result.Capabilities,
					"resources":    result.Resources,
					"warnings":     result.Warnings,
				}))
			}
			ui.NewPrinter(cmd.OutOrStdout()).OrchInit(result)
			return nil
		},
	}

	flags := initCmd.Flags()
	flags.BoolVar(&opts.Force, "force", false, "regenerate managed files, backing up what is replaced")
	flags.BoolVar(&opts.SkipOrchWorkspace, "skip-orch-workspace", false, "record the integration without touching .orchestry")
	flags.BoolVar(&opts.AllowUnavailable, "allow-unavailable", false, "record a degraded integration when ORCH is not installed")
	flags.BoolVar(&asJSON, "json", false, "emit JSON instead of human-readable output")
	return initCmd
}

func newOrchPlanCommand() *cobra.Command {
	var (
		refresh bool
		asJSON  bool
	)

	planCmd := &cobra.Command{
		Use:   "plan",
		Short: "Show what synchronizing would do",
		Long: `Plan compares the Foundry organization with ORCH's current state and produces
a reviewable proposal.

It mutates nothing except the stored plan, so it is safe to run at any time,
including from CI. Applying it is a separate, deliberate act.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			service, err := orchService()
			if err != nil {
				return orchFailure(cmd, asJSON, err)
			}

			plan, err := service.Plan(cmd.Context(), refresh)
			if err != nil {
				return orchFailure(cmd, asJSON, err)
			}

			if asJSON {
				return writeJSON(cmd, orchEnvelope(planStatus(plan), map[string]any{"plan": plan}))
			}

			ui.NewPrinter(cmd.OutOrStdout()).OrchPlan(plan)
			if plan.HasConflicts() {
				return ErrReported
			}
			return nil
		},
	}

	planCmd.Flags().BoolVar(&refresh, "refresh", false, "re-read ORCH state before planning")
	planCmd.Flags().BoolVar(&asJSON, "json", false, "emit JSON instead of human-readable output")
	return planCmd
}

func planStatus(plan orchsync.Plan) string {
	if plan.HasConflicts() {
		return "conflict"
	}
	return "success"
}

func newOrchSyncCommand() *cobra.Command {
	var (
		opts   orchsync.SyncOptions
		asJSON bool
	)

	syncCmd := &cobra.Command{
		Use:   "sync",
		Short: "Apply the stored plan to ORCH",
		Long: `Sync applies the plan created by "foundry orch plan".

It refuses to run without --approve, without a plan, with a plan whose
fingerprint no longer matches the organization, with unresolved conflicts, or
while another synchronization holds the lock. It never deletes ORCH entities
and never prunes what Foundry did not create.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			service, err := orchService()
			if err != nil {
				return orchFailure(cmd, asJSON, err)
			}

			result, syncErr := service.Sync(cmd.Context(), opts)
			if syncErr != nil && result.ID == "" {
				return orchFailure(cmd, asJSON, syncErr)
			}

			if asJSON {
				status := "success"
				if syncErr != nil {
					status = "partial"
				}
				if err := writeJSON(cmd, orchEnvelope(status, map[string]any{"sync": result})); err != nil {
					return err
				}
			} else {
				ui.NewPrinter(cmd.OutOrStdout()).OrchSync(result)
			}

			if syncErr != nil {
				return ErrReported
			}
			return nil
		},
	}

	flags := syncCmd.Flags()
	flags.StringVar(&opts.PlanID, "plan", "", "apply a specific stored plan id")
	flags.BoolVar(&opts.Approve, "approve", false, "apply the plan; without it nothing is written")
	flags.BoolVar(&opts.DryRun, "dry-run", false, "rehearse without touching ORCH")
	flags.BoolVar(&opts.ContinueOnError, "continue-on-error", false, "keep going after a failed operation")
	flags.BoolVar(&asJSON, "json", false, "emit JSON instead of human-readable output")
	return syncCmd
}

func newOrchDiffCommand() *cobra.Command {
	var (
		refresh bool
		asJSON  bool
	)

	diffCmd := &cobra.Command{
		Use:   "diff",
		Short: "Show drift between Foundry and ORCH",
		Long: `Diff reports the difference between the Foundry organization, the last
synchronization and ORCH's current state.

It is read-only and never resolves anything: drift is information for a person
deciding what should happen.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			service, err := orchService()
			if err != nil {
				return orchFailure(cmd, asJSON, err)
			}

			diff, err := service.Diff(cmd.Context())
			if err != nil {
				return orchFailure(cmd, asJSON, err)
			}

			if asJSON {
				return writeJSON(cmd, orchEnvelope("success", map[string]any{"diff": diff}))
			}
			ui.NewPrinter(cmd.OutOrStdout()).OrchDiff(diff)
			return nil
		},
	}

	diffCmd.Flags().BoolVar(&refresh, "refresh", false, "re-read ORCH state before comparing")
	diffCmd.Flags().BoolVar(&asJSON, "json", false, "emit JSON instead of human-readable output")
	return diffCmd
}

func newOrchStatusCommand() *cobra.Command {
	var (
		refresh bool
		asJSON  bool
	)

	statusCmd := &cobra.Command{
		Use:   "status",
		Short: "Show the ORCH integration's state",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			service, err := orchService()
			if err != nil {
				return orchFailure(cmd, asJSON, err)
			}

			summary, err := service.Status(cmd.Context(), refresh)
			if err != nil {
				return orchFailure(cmd, asJSON, err)
			}

			if asJSON {
				return writeJSON(cmd, orchEnvelope("success", map[string]any{"integration": summary}))
			}
			ui.NewPrinter(cmd.OutOrStdout()).OrchStatus(summary)
			return nil
		},
	}

	statusCmd.Flags().BoolVar(&refresh, "refresh", false, "inspect ORCH and recompute drift")
	statusCmd.Flags().BoolVar(&asJSON, "json", false, "emit JSON instead of human-readable output")
	return statusCmd
}

func newOrchValidateCommand() *cobra.Command {
	var asJSON bool

	validateCmd := &cobra.Command{
		Use:   "validate",
		Short: "Check the ORCH integration is complete and consistent",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			service, err := orchService()
			if err != nil {
				return orchFailure(cmd, asJSON, err)
			}

			report := service.Validate(cmd.Context())
			if asJSON {
				if err := writeJSON(cmd, orchEnvelope(validStatus(report), map[string]any{
					"valid":  report.Valid(),
					"checks": report.Checks,
				})); err != nil {
					return err
				}
			} else {
				ui.NewPrinter(cmd.OutOrStdout()).OrchValidation(report)
			}

			if !report.Valid() {
				return ErrReported
			}
			return nil
		},
	}

	validateCmd.Flags().BoolVar(&asJSON, "json", false, "emit JSON instead of human-readable output")
	return validateCmd
}

func validStatus(report orchsync.ValidationReport) string {
	if report.Valid() {
		return "success"
	}
	return "invalid"
}

func newOrchAgentsCommand() *cobra.Command {
	var (
		refresh bool
		asJSON  bool
	)

	agentsCmd := &cobra.Command{
		Use:   "agents",
		Short: "Show how Foundry agents map onto ORCH",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			service, err := orchService()
			if err != nil {
				return orchFailure(cmd, asJSON, err)
			}

			mappings, err := service.Repository().LoadMappings()
			if err != nil {
				return orchFailure(cmd, asJSON, err)
			}

			if asJSON {
				return writeJSON(cmd, orchEnvelope("success", map[string]any{"agents": mappings.Agents}))
			}
			ui.NewPrinter(cmd.OutOrStdout()).OrchAgents(mappings.Agents)
			return nil
		},
	}

	agentsCmd.Flags().BoolVar(&refresh, "refresh", false, "re-read ORCH state first")
	agentsCmd.Flags().BoolVar(&asJSON, "json", false, "emit JSON instead of human-readable output")
	return agentsCmd
}

func newOrchTeamsCommand() *cobra.Command {
	var (
		refresh bool
		asJSON  bool
	)

	teamsCmd := &cobra.Command{
		Use:   "teams",
		Short: "Show how Foundry departments map onto ORCH teams",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			service, err := orchService()
			if err != nil {
				return orchFailure(cmd, asJSON, err)
			}

			mappings, err := service.Repository().LoadMappings()
			if err != nil {
				return orchFailure(cmd, asJSON, err)
			}

			if asJSON {
				return writeJSON(cmd, orchEnvelope("success", map[string]any{"teams": mappings.Teams}))
			}
			ui.NewPrinter(cmd.OutOrStdout()).OrchTeams(mappings.Teams)
			return nil
		},
	}

	teamsCmd.Flags().BoolVar(&refresh, "refresh", false, "re-read ORCH state first")
	teamsCmd.Flags().BoolVar(&asJSON, "json", false, "emit JSON instead of human-readable output")
	return teamsCmd
}

// orchEnvelope builds the shared JSON shape: a version, a status, and the
// command's own payload.
func orchEnvelope(status string, payload map[string]any) map[string]any {
	envelope := map[string]any{"version": orchResultVersion, "status": status}
	for key, value := range payload {
		envelope[key] = value
	}
	return envelope
}

// orchFailure renders a failure: structured in JSON mode, ordinary otherwise.
func orchFailure(cmd *cobra.Command, asJSON bool, err error) error {
	if !asJSON {
		return err
	}
	payload := map[string]any{
		"version": orchResultVersion,
		"status":  "error",
		"code":    orchsync.Code(err),
		"message": err.Error(),
	}
	if writeErr := writeJSON(cmd, payload); writeErr != nil {
		return fmt.Errorf("%w (while reporting: %w)", err, writeErr)
	}
	return ErrReported
}
