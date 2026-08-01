package cmd

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/mnafies/foundry/internal/delivery"
	"github.com/mnafies/foundry/internal/project"
)

// deliveryResultVersion is the schema version of the delivery commands'
// JSON output.
const deliveryResultVersion = 1

func newDeliveryCommand() *cobra.Command {
	deliveryCmd := &cobra.Command{
		Use:   "delivery",
		Short: "Coordinate the reviewed path from a run to an integrated, completed task",
		Long: `Delivery orchestrates the path from a controlled execution run to a reviewed,
locally integrated, verified, and completed task — without owning any of
that state itself. Run lifecycle and evidence stay in "foundry run"; task
lifecycle, review, and completion stay in "foundry task". Delivery
coordinates the gates and approvals between them and leaves a durable audit
trail of the decisions a human made.

It never pushes, never opens a pull request, never deploys, and never
merges or completes anything without an explicit approval flag.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return cmd.Help()
		},
	}

	deliveryCmd.AddCommand(
		newDeliveryPrepareCommand(),
		newDeliveryListCommand(),
		newDeliveryShowCommand(),
		newDeliveryStatusCommand(),
		newDeliveryValidateCommand(),
		newDeliverySubmitCommand(),
		newDeliveryApproveCommand(),
		newDeliveryRejectCommand(),
		newDeliveryIntegrateCommand(),
		newDeliveryVerifyCommand(),
		newDeliveryCompleteCommand(),
		newDeliveryCleanupCommand(),
		newDeliveryFinalizeCommand(),
		newDeliveryAbortCommand(),
	)
	return deliveryCmd
}

// deliveryService builds the delivery service for the project containing
// the working directory.
func deliveryService() (*delivery.Service, error) {
	root, err := project.DiscoverFromWD()
	if err != nil {
		return nil, err
	}
	return delivery.NewService(root, delivery.Options{}), nil
}

func newDeliveryPrepareCommand() *cobra.Command {
	var (
		opts   delivery.PrepareOptions
		asJSON bool
	)
	prepareCmd := &cobra.Command{
		Use:   "prepare <run-id-or-latest>",
		Short: "Validate a run is deliverable and assemble its evidence package",
		Long: `Prepare validates that a run's work outcome succeeded, that it produced
repository changes, and that its task is still open, then records a new
delivery with a bounded evidence package. It never requests review, never
merges, and never completes the task.

--adopt-existing reconstructs an audit delivery from a run that is already
integrated, completed, and/or cleaned up outside the delivery workflow — it
never re-merges, re-completes, or recreates a worktree.`,
		Example: `  foundry delivery prepare run_7ebb738777285618b058894c39731e92
  foundry delivery prepare run_... --adopt-existing`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			service, err := deliveryService()
			if err != nil {
				return deliveryFailure(cmd, asJSON, err)
			}
			result, err := service.Prepare(cmd.Context(), args[0], opts)
			if err != nil {
				return deliveryFailure(cmd, asJSON, err)
			}
			if asJSON {
				return writeJSON(cmd, deliveryPrepareJSON(result))
			}
			printDeliveryPrepared(cmd, result)
			return nil
		},
	}
	flags := prepareCmd.Flags()
	flags.StringVar(&opts.TargetBranch, "target-branch", "", "target branch to integrate into (default: the project's default branch)")
	flags.StringVar(&opts.Reviewer, "reviewer", "", "reviewer agent id/slug, or \"human\"")
	flags.BoolVar(&opts.RefreshEvidence, "refresh-evidence", false, "recompute the evidence package from the worktree")
	flags.BoolVar(&opts.AdoptExisting, "adopt-existing", false, "record an audit delivery for a run already integrated/completed/cleaned")
	flags.BoolVar(&asJSON, "json", false, "emit JSON instead of human-readable output")
	return prepareCmd
}

func newDeliveryListCommand() *cobra.Command {
	var (
		filter delivery.ListFilter
		status string
		asJSON bool
	)
	listCmd := &cobra.Command{
		Use:   "list",
		Short: "List deliveries",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if status != "" {
				filter.Status = delivery.Status(status)
			}
			service, err := deliveryService()
			if err != nil {
				return deliveryFailure(cmd, asJSON, err)
			}
			deliveries, err := service.List(filter)
			if err != nil {
				return deliveryFailure(cmd, asJSON, err)
			}
			if asJSON {
				return writeJSON(cmd, deliveryListJSON(deliveries))
			}
			printDeliveryList(cmd, deliveries)
			return nil
		},
	}
	flags := listCmd.Flags()
	flags.StringVar(&status, "status", "", "limit to a lifecycle status")
	flags.StringVar(&filter.TaskID, "task", "", "limit to a task id")
	flags.StringVar(&filter.RunID, "run", "", "limit to a run id")
	flags.StringVar(&filter.ReviewerID, "reviewer", "", "limit to a reviewer")
	flags.StringVar(&filter.TargetBranch, "target-branch", "", "limit to a target branch")
	flags.BoolVar(&asJSON, "json", false, "emit JSON instead of human-readable output")
	return listCmd
}

func newDeliveryShowCommand() *cobra.Command {
	var asJSON bool
	showCmd := &cobra.Command{
		Use:   "show <delivery-id-or-latest>",
		Short: "Show one delivery in full",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			service, err := deliveryService()
			if err != nil {
				return deliveryFailure(cmd, asJSON, err)
			}
			d, err := service.Show(args[0])
			if err != nil {
				return deliveryFailure(cmd, asJSON, err)
			}
			if asJSON {
				return writeJSON(cmd, deliveryJSON(d))
			}
			printDeliveryDetail(cmd, d)
			return nil
		},
	}
	showCmd.Flags().BoolVar(&asJSON, "json", false, "emit JSON instead of human-readable output")
	return showCmd
}

func newDeliveryStatusCommand() *cobra.Command {
	var (
		opts   delivery.StatusOptions
		asJSON bool
	)
	statusCmd := &cobra.Command{
		Use:   "status <delivery-id-or-latest>",
		Short: "Show a delivery's current lifecycle status",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			service, err := deliveryService()
			if err != nil {
				return deliveryFailure(cmd, asJSON, err)
			}
			view, err := service.Status(cmd.Context(), args[0], opts)
			if err != nil {
				return deliveryFailure(cmd, asJSON, err)
			}
			if asJSON {
				return writeJSON(cmd, deliveryJSON(view.Delivery))
			}
			printDeliveryDetail(cmd, view.Delivery)
			return nil
		},
	}
	flags := statusCmd.Flags()
	flags.BoolVar(&opts.Refresh, "refresh", false, "recompute derived Git information for display, without writing it")
	flags.BoolVar(&asJSON, "json", false, "emit JSON instead of human-readable output")
	return statusCmd
}

func newDeliveryValidateCommand() *cobra.Command {
	var asJSON bool
	validateCmd := &cobra.Command{
		Use:   "validate [delivery-id-or-latest]",
		Short: "Check one delivery, or the entire delivery store, for consistency",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			ref := ""
			if len(args) == 1 {
				ref = args[0]
			}
			service, err := deliveryService()
			if err != nil {
				return deliveryFailure(cmd, asJSON, err)
			}
			reports, err := service.Validate(ref)
			if err != nil {
				return deliveryFailure(cmd, asJSON, err)
			}
			valid := true
			for _, r := range reports {
				if !r.Valid {
					valid = false
				}
			}
			if asJSON {
				if err := writeJSON(cmd, deliveryValidateJSON(reports, valid)); err != nil {
					return err
				}
			} else {
				printDeliveryValidation(cmd, reports, valid)
			}
			if !valid {
				return ErrReported
			}
			return nil
		},
	}
	validateCmd.Flags().BoolVar(&asJSON, "json", false, "emit JSON instead of human-readable output")
	return validateCmd
}

func newDeliverySubmitCommand() *cobra.Command {
	var (
		opts   delivery.SubmitOptions
		asJSON bool
	)
	submitCmd := &cobra.Command{
		Use:   "submit <delivery-id-or-latest>",
		Short: "Submit a prepared delivery for review",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			service, err := deliveryService()
			if err != nil {
				return deliveryFailure(cmd, asJSON, err)
			}
			result, err := service.Submit(cmd.Context(), args[0], opts)
			if err != nil {
				return deliveryFailure(cmd, asJSON, err)
			}
			if asJSON {
				return writeJSON(cmd, deliverySubmitJSON(result))
			}
			printDeliverySubmitted(cmd, result)
			return nil
		},
	}
	flags := submitCmd.Flags()
	flags.BoolVar(&opts.Approve, "approve", false, "explicitly approve submitting this delivery (required)")
	flags.StringVar(&opts.Summary, "summary", "", "optional note about what is being submitted")
	flags.StringVar(&opts.Reviewer, "reviewer", "", "reviewer agent id/slug, or \"human\"")
	flags.BoolVar(&asJSON, "json", false, "emit JSON instead of human-readable output")
	return submitCmd
}

func newDeliveryApproveCommand() *cobra.Command {
	var (
		opts   delivery.ApproveOptions
		asJSON bool
	)
	approveCmd := &cobra.Command{
		Use:   "approve <delivery-id-or-latest>",
		Short: "Record an approving review",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			service, err := deliveryService()
			if err != nil {
				return deliveryFailure(cmd, asJSON, err)
			}
			result, err := service.Approve(cmd.Context(), args[0], opts)
			if err != nil {
				return deliveryFailure(cmd, asJSON, err)
			}
			if asJSON {
				return writeJSON(cmd, deliveryApproveJSON(result))
			}
			printDeliveryApproved(cmd, result)
			return nil
		},
	}
	flags := approveCmd.Flags()
	flags.StringVar(&opts.Reviewer, "reviewer", "", "reviewer agent id/slug, or \"human\"")
	flags.StringVar(&opts.Summary, "summary", "", "review summary (required)")
	flags.BoolVar(&opts.Approve, "approve", false, "explicitly approve recording this review (required)")
	flags.BoolVar(&asJSON, "json", false, "emit JSON instead of human-readable output")
	return approveCmd
}

func newDeliveryRejectCommand() *cobra.Command {
	var (
		opts   delivery.RejectOptions
		asJSON bool
	)
	rejectCmd := &cobra.Command{
		Use:   "reject <delivery-id-or-latest>",
		Short: "Record a rejecting review and request changes",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			service, err := deliveryService()
			if err != nil {
				return deliveryFailure(cmd, asJSON, err)
			}
			result, err := service.Reject(cmd.Context(), args[0], opts)
			if err != nil {
				return deliveryFailure(cmd, asJSON, err)
			}
			if asJSON {
				return writeJSON(cmd, deliveryRejectJSON(result))
			}
			printDeliveryRejected(cmd, result)
			return nil
		},
	}
	flags := rejectCmd.Flags()
	flags.StringVar(&opts.Reviewer, "reviewer", "", "reviewer agent id/slug, or \"human\"")
	flags.StringVar(&opts.Summary, "summary", "", "what needs to change (required)")
	flags.BoolVar(&opts.Approve, "approve", false, "explicitly approve recording this rejection (required)")
	flags.BoolVar(&asJSON, "json", false, "emit JSON instead of human-readable output")
	return rejectCmd
}

func newDeliveryIntegrateCommand() *cobra.Command {
	var (
		opts   delivery.IntegrateOptions
		asJSON bool
	)
	integrateCmd := &cobra.Command{
		Use:   "integrate <delivery-id-or-latest>",
		Short: "Merge an approved delivery's source branch into its target branch",
		Long: `Integrate merges locally, with no push. It refuses unless the delivery is
approved, the target branch's working tree is clean, and no other Git
operation is in progress. On any merge conflict it aborts immediately,
leaving the target branch exactly as it found it. A source commit already
reachable from the target branch is detected and recorded idempotently,
without creating a second merge.`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			service, err := deliveryService()
			if err != nil {
				return deliveryFailure(cmd, asJSON, err)
			}
			result, err := service.Integrate(cmd.Context(), args[0], opts)
			if err != nil {
				return deliveryFailure(cmd, asJSON, err)
			}
			if asJSON {
				return writeJSON(cmd, deliveryIntegrateJSON(result))
			}
			printDeliveryIntegrated(cmd, result)
			return nil
		},
	}
	flags := integrateCmd.Flags()
	flags.BoolVar(&opts.Approve, "approve", false, "explicitly approve integrating this delivery (required)")
	flags.StringVar(&opts.Strategy, "strategy", "", "no-ff (default) or ff-only")
	flags.StringVar(&opts.Message, "message", "", "merge commit message (default: a deterministic one)")
	flags.StringVar(&opts.TargetBranch, "target-branch", "", "override the delivery's recorded target branch")
	flags.BoolVar(&asJSON, "json", false, "emit JSON instead of human-readable output")
	return integrateCmd
}

func newDeliveryVerifyCommand() *cobra.Command {
	var (
		opts   delivery.VerifyOptions
		asJSON bool
	)
	verifyCmd := &cobra.Command{
		Use:   "verify <delivery-id-or-latest>",
		Short: "Run safe, built-in checks against an integrated delivery",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			service, err := deliveryService()
			if err != nil {
				return deliveryFailure(cmd, asJSON, err)
			}
			result, err := service.Verify(cmd.Context(), args[0], opts)
			if err != nil {
				return deliveryFailure(cmd, asJSON, err)
			}
			if asJSON {
				return writeJSON(cmd, deliveryVerifyJSON(result))
			}
			printDeliveryVerified(cmd, result)
			return nil
		},
	}
	flags := verifyCmd.Flags()
	flags.BoolVar(&opts.RefreshEvidence, "refresh-evidence", false, "recompute the evidence package before verifying")
	flags.StringVar(&opts.RecordTest, "record-test", "", "record a test name/command as evidence (never executed)")
	flags.StringVar(&opts.RecordCheck, "record-check", "", "record a check name as evidence (never executed)")
	flags.BoolVar(&opts.Approve, "approve", false, "accepted for forward compatibility; verify has no approval gate today")
	flags.BoolVar(&asJSON, "json", false, "emit JSON instead of human-readable output")
	return verifyCmd
}

func newDeliveryCompleteCommand() *cobra.Command {
	var (
		opts   delivery.CompleteOptions
		asJSON bool
	)
	completeCmd := &cobra.Command{
		Use:   "complete <delivery-id-or-latest>",
		Short: "Complete the task a verified, reviewed delivery integrates",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			service, err := deliveryService()
			if err != nil {
				return deliveryFailure(cmd, asJSON, err)
			}
			result, err := service.Complete(cmd.Context(), args[0], opts)
			if err != nil {
				return deliveryFailure(cmd, asJSON, err)
			}
			if asJSON {
				return writeJSON(cmd, deliveryCompleteJSON(result))
			}
			printDeliveryCompleted(cmd, result)
			return nil
		},
	}
	flags := completeCmd.Flags()
	flags.BoolVar(&opts.Approve, "approve", false, "explicitly approve completing this delivery (required)")
	flags.BoolVar(&opts.Accept, "accept", false, "confirm acceptance criteria are met (required)")
	flags.StringVar(&opts.CompletedBy, "completed-by", "", "human or agent id/slug who completed it")
	flags.StringVar(&opts.Summary, "summary", "", "completion summary (required)")
	flags.StringArrayVar(&opts.Evidence, "evidence", nil, "additional evidence entry; repeatable")
	flags.BoolVar(&asJSON, "json", false, "emit JSON instead of human-readable output")
	return completeCmd
}

func newDeliveryCleanupCommand() *cobra.Command {
	var (
		opts   delivery.CleanupOptions
		asJSON bool
	)
	cleanupCmd := &cobra.Command{
		Use:   "cleanup <delivery-id-or-latest>",
		Short: "Remove a completed delivery's run worktree",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			service, err := deliveryService()
			if err != nil {
				return deliveryFailure(cmd, asJSON, err)
			}
			result, err := service.Cleanup(cmd.Context(), args[0], opts)
			if err != nil {
				return deliveryFailure(cmd, asJSON, err)
			}
			if asJSON {
				return writeJSON(cmd, deliveryCleanupJSON(result))
			}
			printDeliveryCleaned(cmd, result)
			return nil
		},
	}
	flags := cleanupCmd.Flags()
	flags.BoolVar(&opts.Approve, "approve", false, "explicitly approve cleanup (required)")
	flags.BoolVar(&opts.DeleteBranch, "delete-branch", false, "also delete the source branch (requires it to be integrated)")
	flags.BoolVar(&opts.Force, "force", false, "allow deleting an unintegrated branch")
	flags.BoolVar(&asJSON, "json", false, "emit JSON instead of human-readable output")
	return cleanupCmd
}

func newDeliveryFinalizeCommand() *cobra.Command {
	var (
		opts   delivery.FinalizeOptions
		asJSON bool
	)
	finalizeCmd := &cobra.Command{
		Use:   "finalize <delivery-id-or-latest>",
		Short: "Coordinate only the eligible remaining delivery steps",
		Long: `Finalize walks integrate -> verify -> complete -> cleanup, performing only the
steps a delivery is currently eligible for and whose corresponding approval
flag was given. It stops immediately on the first failed gate, never infers
approval, and never pushes.`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			service, err := deliveryService()
			if err != nil {
				return deliveryFailure(cmd, asJSON, err)
			}
			result, err := service.Finalize(cmd.Context(), args[0], opts)
			if err != nil {
				return deliveryFailure(cmd, asJSON, err)
			}
			if asJSON {
				return writeJSON(cmd, deliveryFinalizeJSON(result))
			}
			printDeliveryFinalized(cmd, result)
			return nil
		},
	}
	flags := finalizeCmd.Flags()
	flags.BoolVar(&opts.ApproveIntegration, "approve-integration", false, "approve the integrate step, if eligible")
	flags.BoolVar(&opts.ApproveCompletion, "approve-completion", false, "approve the complete step, if eligible")
	flags.BoolVar(&opts.ApproveCleanup, "approve-cleanup", false, "approve the cleanup step, if eligible")
	flags.BoolVar(&opts.Accept, "accept", false, "confirm acceptance criteria are met (required for the complete step)")
	flags.StringVar(&opts.CompletedBy, "completed-by", "", "human or agent id/slug who completed it")
	flags.StringVar(&opts.Summary, "summary", "", "completion summary (required for the complete step)")
	flags.BoolVar(&opts.DeleteBranch, "delete-branch", false, "also delete the source branch during the cleanup step")
	flags.StringVar(&opts.RecordTest, "record-test", "", "record a test name/command as evidence for the verify step (never executed)")
	flags.StringVar(&opts.RecordCheck, "record-check", "", "record a check name as evidence for the verify step (never executed)")
	flags.BoolVar(&asJSON, "json", false, "emit JSON instead of human-readable output")
	return finalizeCmd
}

func newDeliveryAbortCommand() *cobra.Command {
	var (
		opts   delivery.AbortOptions
		asJSON bool
	)
	abortCmd := &cobra.Command{
		Use:   "abort <delivery-id-or-latest>",
		Short: "Abandon a delivery without cancelling its task or discarding its run",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			service, err := deliveryService()
			if err != nil {
				return deliveryFailure(cmd, asJSON, err)
			}
			result, err := service.Abort(cmd.Context(), args[0], opts)
			if err != nil {
				return deliveryFailure(cmd, asJSON, err)
			}
			if asJSON {
				return writeJSON(cmd, deliveryAbortJSON(result))
			}
			printDeliveryAborted(cmd, result)
			return nil
		},
	}
	flags := abortCmd.Flags()
	flags.BoolVar(&opts.Approve, "approve", false, "explicitly approve aborting this delivery (required)")
	flags.StringVar(&opts.Reason, "reason", "", "why the delivery is being aborted (required)")
	flags.BoolVar(&opts.CleanupWorktree, "cleanup-worktree", false, "also remove the run's worktree, if safe to do so")
	flags.BoolVar(&asJSON, "json", false, "emit JSON instead of human-readable output")
	return abortCmd
}

// deliveryFailure renders a failure: structured in JSON mode, ordinary
// otherwise.
func deliveryFailure(cmd *cobra.Command, asJSON bool, err error) error {
	if !asJSON {
		return err
	}
	payload := map[string]any{
		"version": deliveryResultVersion,
		"status":  "error",
		"code":    delivery.Code(err),
		"message": err.Error(),
	}
	if writeErr := writeJSON(cmd, payload); writeErr != nil {
		return fmt.Errorf("%w (while reporting: %w)", err, writeErr)
	}
	return ErrReported
}
