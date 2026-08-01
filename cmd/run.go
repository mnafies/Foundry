package cmd

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/mnafies/foundry/internal/delivery"
	"github.com/mnafies/foundry/internal/project"
	"github.com/mnafies/foundry/internal/run"
)

// runResultVersion is the schema version of the run commands' JSON output.
const runResultVersion = 1

func newRunCommand() *cobra.Command {
	runCmd := &cobra.Command{
		Use:   "run",
		Short: "Controlled provider execution: prepare, start, and supervise AI runs",
		Long: `A run is one controlled invocation of an AI provider CLI against a task, inside
its own isolated Git worktree and branch.

Foundry decides what runs, when, and under what approval — it never merges,
pushes, opens a pull request, deploys, or marks a task complete on its own.
A run succeeding only means the provider process exited zero; a human (or an
explicit follow-up command) still decides whether the work is accepted.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return cmd.Help()
		},
	}

	runCmd.AddCommand(
		newRunPrepareCommand(),
		newRunStartCommand(),
		newRunStatusCommand(),
		newRunListCommand(),
		newRunShowCommand(),
		newRunLogsCommand(),
		newRunStopCommand(),
		newRunResumeCommand(),
		newRunEvidenceCommand(),
		newRunValidateCommand(),
		newRunCleanupCommand(),
	)
	return runCmd
}

// runService builds the run service for the project containing the working
// directory.
func runService() (*run.Service, error) {
	root, err := project.DiscoverFromWD()
	if err != nil {
		return nil, err
	}
	return run.NewService(root, run.Options{}), nil
}

func newRunPrepareCommand() *cobra.Command {
	var (
		opts   run.PrepareOptions
		asJSON bool
	)

	prepareCmd := &cobra.Command{
		Use:   "prepare <task-id-or-slug>",
		Short: "Validate a task and prepare an isolated run: worktree, branch, prompt",
		Long: `Prepare validates the task, its dependencies, its assignee, and the provider
that would run it, then creates an isolated Git worktree and branch and
assembles prompt.md and context.md. It never invokes the provider and never
changes the task's own status — preparing work is not doing it.`,
		Example: `  foundry run prepare define-securelens-mvp-product-scope
  foundry run prepare define-securelens-mvp-product-scope --plan latest`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			service, err := runService()
			if err != nil {
				return runFailure(cmd, asJSON, err)
			}
			result, err := service.Prepare(cmd.Context(), args[0], opts)
			if err != nil {
				return runFailure(cmd, asJSON, err)
			}
			if asJSON {
				return writeJSON(cmd, runPrepareJSON(result))
			}
			printRunPrepared(cmd, result)
			return nil
		},
	}

	flags := prepareCmd.Flags()
	flags.StringVar(&opts.Plan, "plan", "", "plan id or \"latest\" to link this run to a plan (optional)")
	flags.StringVar(&opts.Agent, "agent", "", "override the task's assignee")
	flags.StringVar(&opts.Provider, "provider", "", "override the resolved provider")
	flags.StringVar(&opts.BaseBranch, "base", "", "base branch to isolate from (default: the project's default branch)")
	flags.DurationVar(&opts.Timeout, "timeout", 0, "override the default execution timeout")
	flags.BoolVar(&opts.NoWorktree, "no-worktree", false, "skip creating a Git worktree (for testing only)")
	flags.BoolVar(&opts.ExpectChanges, "expect-changes", false, "override: this task's type default and require a repository change")
	flags.BoolVar(&opts.AllowNoChanges, "allow-no-changes", false, "override: this task's type default and allow no repository change")
	flags.BoolVar(&asJSON, "json", false, "emit JSON instead of human-readable output")
	return prepareCmd
}

func newRunStartCommand() *cobra.Command {
	var (
		opts   run.StartOptions
		asJSON bool
	)

	startCmd := &cobra.Command{
		Use:   "start <run-id-or-latest>",
		Short: "Start a prepared run's provider process",
		Long: `Start requires --approve: there is no way to invoke a provider without an
explicit human gate. v0.1 runs the provider in the foreground only — the
command blocks until the provider exits or times out.`,
		Example: `  foundry run start latest --approve
  foundry run start latest --approve --foreground`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			service, err := runService()
			if err != nil {
				return runFailure(cmd, asJSON, err)
			}
			result, err := service.Start(cmd.Context(), args[0], opts)
			if err != nil {
				return runFailure(cmd, asJSON, err)
			}
			if asJSON {
				return writeJSON(cmd, runStartJSON(result))
			}
			printRunStarted(cmd, result)
			return nil
		},
	}

	flags := startCmd.Flags()
	flags.BoolVar(&opts.Approve, "approve", false, "explicitly approve starting the provider (required)")
	flags.BoolVar(&opts.Foreground, "foreground", true, "run in the foreground (v0.1 supports no other mode)")
	flags.DurationVar(&opts.Timeout, "timeout", 0, "override the run's configured timeout")
	flags.BoolVar(&asJSON, "json", false, "emit JSON instead of human-readable output")
	return startCmd
}

func newRunStatusCommand() *cobra.Command {
	var asJSON bool

	statusCmd := &cobra.Command{
		Use:   "status <run-id-or-latest>",
		Short: "Show a run's current lifecycle status",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			service, err := runService()
			if err != nil {
				return runFailure(cmd, asJSON, err)
			}
			view, err := service.Status(args[0])
			if err != nil {
				return runFailure(cmd, asJSON, err)
			}
			if asJSON {
				return writeJSON(cmd, runStatusJSON(view))
			}
			printRunStatus(cmd, view)
			return nil
		},
	}
	statusCmd.Flags().BoolVar(&asJSON, "json", false, "emit JSON instead of human-readable output")
	return statusCmd
}

func newRunListCommand() *cobra.Command {
	var (
		filter run.ListFilter
		status string
		asJSON bool
	)

	listCmd := &cobra.Command{
		Use:   "list",
		Short: "List runs",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if status != "" {
				filter.Status = run.Status(status)
			}
			service, err := runService()
			if err != nil {
				return runFailure(cmd, asJSON, err)
			}
			runs, err := service.List(filter)
			if err != nil {
				return runFailure(cmd, asJSON, err)
			}
			if asJSON {
				return writeJSON(cmd, runListJSON(runs))
			}
			printRunList(cmd, runs)
			return nil
		},
	}

	flags := listCmd.Flags()
	flags.StringVar(&filter.TaskID, "task", "", "limit to a task id")
	flags.StringVar(&status, "status", "", "limit to a lifecycle status")
	flags.BoolVar(&filter.Active, "active", false, "limit to active runs")
	flags.BoolVar(&asJSON, "json", false, "emit JSON instead of human-readable output")
	return listCmd
}

func newRunShowCommand() *cobra.Command {
	var asJSON bool

	showCmd := &cobra.Command{
		Use:   "show <run-id-or-latest>",
		Short: "Show one run in full",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			service, err := runService()
			if err != nil {
				return runFailure(cmd, asJSON, err)
			}
			result, err := service.Show(args[0])
			if err != nil {
				return runFailure(cmd, asJSON, err)
			}
			deliveries := runDeliveries(result.ID)
			if asJSON {
				return writeJSON(cmd, runShowJSON(result, deliveries))
			}
			printRunDetail(cmd, result, deliveries)
			return nil
		},
	}
	showCmd.Flags().BoolVar(&asJSON, "json", false, "emit JSON instead of human-readable output")
	return showCmd
}

func newRunLogsCommand() *cobra.Command {
	var (
		opts   run.LogsOptions
		asJSON bool
		stderr bool
		stdout bool
	)

	logsCmd := &cobra.Command{
		Use:   "logs <run-id-or-latest>",
		Short: "Show a run's captured stdout/stderr",
		Example: `  foundry run logs latest
  foundry run logs latest --tail 100 --stream stdout
  foundry run logs latest --stderr`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			// --stderr/--stdout are shorthands for --stream; when given,
			// they take precedence over --stream so "--stderr" alone is
			// always enough, without also having to pass --stream stderr.
			switch {
			case stderr:
				opts.Stream = "stderr"
			case stdout:
				opts.Stream = "stdout"
			}
			service, err := runService()
			if err != nil {
				return runFailure(cmd, asJSON, err)
			}
			result, err := service.Logs(args[0], opts)
			if err != nil {
				return runFailure(cmd, asJSON, err)
			}
			if asJSON {
				return writeJSON(cmd, runLogsJSON(result))
			}
			printRunLogs(cmd, result)
			return nil
		},
	}

	flags := logsCmd.Flags()
	flags.StringVar(&opts.Stream, "stream", "", "stdout, stderr, or empty for both")
	flags.BoolVar(&stderr, "stderr", false, "shorthand for --stream stderr")
	flags.BoolVar(&stdout, "stdout", false, "shorthand for --stream stdout")
	flags.IntVar(&opts.Tail, "tail", 0, "show only the last N lines per stream")
	flags.BoolVar(&asJSON, "json", false, "emit JSON instead of human-readable output")
	return logsCmd
}

func newRunStopCommand() *cobra.Command {
	var (
		opts   run.StopOptions
		asJSON bool
	)

	stopCmd := &cobra.Command{
		Use:   "stop <run-id-or-latest>",
		Short: "Stop a running or starting run",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			service, err := runService()
			if err != nil {
				return runFailure(cmd, asJSON, err)
			}
			result, err := service.Stop(cmd.Context(), args[0], opts)
			if err != nil {
				return runFailure(cmd, asJSON, err)
			}
			if asJSON {
				return writeJSON(cmd, runStopJSON(result))
			}
			printRunStopped(cmd, result)
			return nil
		},
	}

	flags := stopCmd.Flags()
	flags.StringVar(&opts.Reason, "reason", "", "why the run is being stopped")
	flags.DurationVar(&opts.GracePeriod, "grace-period", 0, "override the configured stop grace period")
	flags.BoolVar(&asJSON, "json", false, "emit JSON instead of human-readable output")
	return stopCmd
}

func newRunResumeCommand() *cobra.Command {
	var (
		opts   run.ResumeOptions
		asJSON bool
	)

	resumeCmd := &cobra.Command{
		Use:   "resume <run-id-or-latest>",
		Short: "Resume a stopped or failed run in its same worktree",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			service, err := runService()
			if err != nil {
				return runFailure(cmd, asJSON, err)
			}
			result, err := service.Resume(cmd.Context(), args[0], opts)
			if err != nil {
				return runFailure(cmd, asJSON, err)
			}
			if asJSON {
				return writeJSON(cmd, runStartJSON(result))
			}
			printRunStarted(cmd, result)
			return nil
		},
	}

	flags := resumeCmd.Flags()
	flags.BoolVar(&opts.Approve, "approve", false, "explicitly approve resuming the provider (required)")
	flags.BoolVar(&opts.Foreground, "foreground", true, "run in the foreground (v0.1 supports no other mode)")
	flags.StringVar(&opts.Notes, "notes", "", "operator notes about why this is being resumed")
	flags.BoolVar(&asJSON, "json", false, "emit JSON instead of human-readable output")
	return resumeCmd
}

func newRunEvidenceCommand() *cobra.Command {
	var (
		opts   run.EvidenceOptions
		asJSON bool
	)

	evidenceCmd := &cobra.Command{
		Use:   "evidence <run-id-or-latest>",
		Short: "Capture or show a run's evidence: diff, commits, exit code, logs",
		Example: `  foundry run evidence latest
  foundry run evidence latest --refresh
  foundry run evidence latest --add-test "go test ./..."`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			service, err := runService()
			if err != nil {
				return runFailure(cmd, asJSON, err)
			}
			result, err := service.Evidence(cmd.Context(), args[0], opts)
			if err != nil {
				return runFailure(cmd, asJSON, err)
			}
			if asJSON {
				return writeJSON(cmd, runEvidenceJSON(result))
			}
			printRunEvidence(cmd, result)
			return nil
		},
	}

	flags := evidenceCmd.Flags()
	flags.BoolVar(&opts.Refresh, "refresh", false, "recompute the Git-derived fields")
	flags.StringVar(&opts.AddTest, "add-test", "", "record a test name/command as evidence (never executed)")
	flags.StringVar(&opts.AddNote, "add-note", "", "add a free-form note")
	flags.BoolVar(&asJSON, "json", false, "emit JSON instead of human-readable output")
	return evidenceCmd
}

func newRunValidateCommand() *cobra.Command {
	var (
		opts   run.ValidateOptions
		asJSON bool
	)

	validateCmd := &cobra.Command{
		Use:   "validate [run-id-or-latest]",
		Short: "Check one run, or the entire run store, for consistency",
		Long: `Validate checks one run, or the entire run store, for consistency.

--reconcile additionally re-classifies a run's stored outcome from its
already-persisted evidence (logs, and the worktree if it still exists),
without rerunning the provider. It exists for runs classified "succeeded"
before this release's evidence-aware policy existed — it never runs on its
own during an ordinary "run validate" or "run show".`,
		Example: `  foundry run validate latest
  foundry run validate run_7ebb738777285618b058894c39731e92 --reconcile`,
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			ref := ""
			if len(args) == 1 {
				ref = args[0]
			}
			service, err := runService()
			if err != nil {
				return runFailure(cmd, asJSON, err)
			}
			reports, err := service.Validate(cmd.Context(), ref, opts)
			if err != nil {
				return runFailure(cmd, asJSON, err)
			}
			valid := true
			for _, r := range reports {
				if !r.Valid {
					valid = false
				}
			}
			if asJSON {
				if err := writeJSON(cmd, runValidateJSON(reports, valid)); err != nil {
					return err
				}
			} else {
				printRunValidation(cmd, reports, valid)
			}
			if !valid {
				return ErrReported
			}
			return nil
		},
	}
	validateCmd.Flags().BoolVar(&opts.Reconcile, "reconcile", false, "re-classify a stored outcome from its existing evidence, without rerunning the provider")
	validateCmd.Flags().BoolVar(&asJSON, "json", false, "emit JSON instead of human-readable output")
	return validateCmd
}

func newRunCleanupCommand() *cobra.Command {
	var (
		opts   run.CleanupOptions
		asJSON bool
	)

	cleanupCmd := &cobra.Command{
		Use:   "cleanup <run-id-or-latest>",
		Short: "Remove a finished run's worktree (metadata and logs are kept)",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			service, err := runService()
			if err != nil {
				return runFailure(cmd, asJSON, err)
			}
			result, err := service.Cleanup(cmd.Context(), args[0], opts)
			if err != nil {
				return runFailure(cmd, asJSON, err)
			}
			if asJSON {
				return writeJSON(cmd, runCleanupJSON(result))
			}
			printRunCleaned(cmd, result)
			return nil
		},
	}

	flags := cleanupCmd.Flags()
	flags.BoolVar(&opts.Approve, "approve", false, "explicitly approve cleanup (required)")
	flags.BoolVar(&opts.DeleteBranch, "delete-branch", false, "also delete the run's branch")
	flags.BoolVar(&opts.Force, "force", false, "allow deleting a branch with unmerged commits")
	flags.BoolVar(&asJSON, "json", false, "emit JSON instead of human-readable output")
	return cleanupCmd
}

// runDeliveries looks up a run's deliveries for "run show". It degrades to
// nil on any error: an absent or unreadable delivery store must never
// break showing the run itself, since a run may exist without a delivery,
// and delivery is never required for run validity.
func runDeliveries(runID string) []delivery.Delivery {
	root, err := project.DiscoverFromWD()
	if err != nil {
		return nil
	}
	service := delivery.NewService(root, delivery.Options{})
	initialized, err := service.Initialized()
	if err != nil || !initialized {
		return nil
	}
	deliveries, err := service.List(delivery.ListFilter{RunID: runID})
	if err != nil {
		return nil
	}
	return deliveries
}

// runFailure renders a failure: structured in JSON mode, ordinary otherwise.
func runFailure(cmd *cobra.Command, asJSON bool, err error) error {
	if !asJSON {
		return err
	}
	payload := map[string]any{
		"version": runResultVersion,
		"status":  "error",
		"code":    run.Code(err),
		"message": err.Error(),
	}
	if writeErr := writeJSON(cmd, payload); writeErr != nil {
		return fmt.Errorf("%w (while reporting: %w)", err, writeErr)
	}
	return ErrReported
}
