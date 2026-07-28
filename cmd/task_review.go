package cmd

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/mnafies/foundry/internal/task"
)

func newTaskReviewCommand() *cobra.Command {
	reviewCmd := &cobra.Command{
		Use:   "review",
		Short: "Manage task review state",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return cmd.Help()
		},
	}
	reviewCmd.AddCommand(
		newTaskReviewRequestCommand(),
		newTaskReviewApproveCommand(),
		newTaskReviewRejectCommand(),
	)
	return reviewCmd
}

func newTaskReviewRequestCommand() *cobra.Command {
	var asJSON bool

	requestCmd := &cobra.Command{
		Use:   "request <task-id-or-slug>",
		Short: "Move a task into review",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			service, err := taskService()
			if err != nil {
				return taskFailure(cmd, asJSON, err)
			}
			t, err := service.RequestReview(args[0])
			if err != nil {
				return taskFailure(cmd, asJSON, err)
			}
			if asJSON {
				return writeJSON(cmd, taskJSON(t))
			}
			fmt.Fprintf(cmd.OutOrStdout(), "%s is now in review\n", t.Title)
			return nil
		},
	}
	requestCmd.Flags().BoolVar(&asJSON, "json", false, "emit JSON instead of human-readable output")
	return requestCmd
}

func newTaskReviewApproveCommand() *cobra.Command {
	var (
		opts   task.ApproveReviewOptions
		asJSON bool
	)

	approveCmd := &cobra.Command{
		Use:   "approve <task-id-or-slug>",
		Short: "Approve a task's review",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			service, err := taskService()
			if err != nil {
				return taskFailure(cmd, asJSON, err)
			}
			t, err := service.ApproveReview(args[0], opts)
			if err != nil {
				return taskFailure(cmd, asJSON, err)
			}
			if asJSON {
				return writeJSON(cmd, taskJSON(t))
			}
			fmt.Fprintf(cmd.OutOrStdout(), "%s's review is approved\n", t.Title)
			return nil
		},
	}
	approveCmd.Flags().StringVar(&opts.Reviewer, "reviewer", "", "the reviewer agent id or slug")
	approveCmd.Flags().StringVar(&opts.Summary, "summary", "", "review summary")
	approveCmd.Flags().BoolVar(&asJSON, "json", false, "emit JSON instead of human-readable output")
	return approveCmd
}

func newTaskReviewRejectCommand() *cobra.Command {
	var (
		opts   task.RejectReviewOptions
		asJSON bool
	)

	rejectCmd := &cobra.Command{
		Use:   "reject <task-id-or-slug>",
		Short: "Reject a task's review, returning it to in_progress",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			service, err := taskService()
			if err != nil {
				return taskFailure(cmd, asJSON, err)
			}
			t, err := service.RejectReview(args[0], opts)
			if err != nil {
				return taskFailure(cmd, asJSON, err)
			}
			if asJSON {
				return writeJSON(cmd, taskJSON(t))
			}
			fmt.Fprintf(cmd.OutOrStdout(), "%s's review was rejected: %s\n", t.Title, t.Review.Summary)
			return nil
		},
	}
	rejectCmd.Flags().StringVar(&opts.Reviewer, "reviewer", "", "the reviewer agent id or slug")
	rejectCmd.Flags().StringVar(&opts.Reason, "reason", "", "why the review was rejected (required)")
	rejectCmd.Flags().BoolVar(&asJSON, "json", false, "emit JSON instead of human-readable output")
	return rejectCmd
}
