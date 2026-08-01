package cmd

import (
	"fmt"
	"io"
	"text/tabwriter"

	"github.com/spf13/cobra"

	"github.com/mnafies/foundry/internal/delivery"
)

// deliveryRecommendation is the next command an operator should run for a
// delivery, decided from its own lifecycle status — the single resolver
// every delivery display path uses, so a printed recommendation is never
// one a subsequent command would actually refuse.
func deliveryRecommendation(d delivery.Delivery) string {
	switch d.Status {
	case delivery.StatusPrepared:
		return fmt.Sprintf("foundry delivery submit %s --approve", d.ID)
	case delivery.StatusChangesRequested:
		return fmt.Sprintf("foundry delivery submit %s --approve", d.ID)
	case delivery.StatusInReview:
		return fmt.Sprintf("foundry delivery approve %s --reviewer <agent-id-or-slug> --summary \"...\"", d.ID)
	case delivery.StatusApproved:
		return fmt.Sprintf("foundry delivery integrate %s --approve", d.ID)
	case delivery.StatusIntegrated:
		return fmt.Sprintf("foundry delivery verify %s", d.ID)
	case delivery.StatusVerified:
		return fmt.Sprintf("foundry delivery complete %s --approve --accept --summary \"...\"", d.ID)
	case delivery.StatusCompleted:
		return fmt.Sprintf("foundry delivery cleanup %s --approve", d.ID)
	default:
		return ""
	}
}

func printDeliverySummary(out io.Writer, d delivery.Delivery) {
	tw := tabwriter.NewWriter(out, 0, 0, 2, ' ', 0)
	fmt.Fprintf(tw, "ID\t%s\n", d.ID)
	fmt.Fprintf(tw, "Status\t%s\n", d.Status)
	fmt.Fprintf(tw, "Run\t%s\n", d.RunID)
	fmt.Fprintf(tw, "Task\t%s\n", d.TaskID)
	fmt.Fprintf(tw, "Source Branch\t%s\n", d.Source.Branch)
	fmt.Fprintf(tw, "Target Branch\t%s\n", d.Target.Branch)
	fmt.Fprintf(tw, "Changed Files\t%d\n", len(d.Evidence.ChangedFiles))
	tw.Flush()

	fmt.Fprintln(out, "\nReview")
	fmt.Fprintln(out, "--------------------------------")
	rtw := tabwriter.NewWriter(out, 0, 0, 2, ' ', 0)
	required := "no"
	if d.Review.Required {
		required = "yes"
	}
	fmt.Fprintf(rtw, "Required\t%s\n", required)
	fmt.Fprintf(rtw, "Status\t%s\n", d.Review.Status)
	if d.Review.ReviewerID != "" {
		fmt.Fprintf(rtw, "Reviewer\t%s\n", d.Review.ReviewerID)
	}
	if d.Review.Summary != "" {
		fmt.Fprintf(rtw, "Summary\t%s\n", d.Review.Summary)
	}
	rtw.Flush()

	fmt.Fprintln(out, "\nIntegration")
	fmt.Fprintln(out, "--------------------------------")
	itw := tabwriter.NewWriter(out, 0, 0, 2, ' ', 0)
	fmt.Fprintf(itw, "Status\t%s\n", d.Integration.Status)
	if d.Integration.MergeCommit != "" {
		fmt.Fprintf(itw, "Merge Commit\t%s\n", d.Integration.MergeCommit)
	}
	if d.Integration.AlreadyIntegrated {
		fmt.Fprintf(itw, "Already Integrated\tyes\n")
	}
	itw.Flush()

	if d.Verification.Status != "pending" || d.Status == delivery.StatusIntegrated {
		fmt.Fprintln(out, "\nVerification")
		fmt.Fprintln(out, "--------------------------------")
		vtw := tabwriter.NewWriter(out, 0, 0, 2, ' ', 0)
		fmt.Fprintf(vtw, "Status\t%s\n", d.Verification.Status)
		if d.Verification.DiffCheck != "" {
			fmt.Fprintf(vtw, "Diff Check\t%s\n", d.Verification.DiffCheck)
		}
		fmt.Fprintf(vtw, "Recorded Tests\t%d\n", len(d.Verification.Tests)+len(d.Evidence.RecordedTests))
		vtw.Flush()
	}

	if d.Completion.Status != "pending" {
		fmt.Fprintln(out, "\nCompletion")
		fmt.Fprintln(out, "--------------------------------")
		ctw := tabwriter.NewWriter(out, 0, 0, 2, ' ', 0)
		fmt.Fprintf(ctw, "Status\t%s\n", d.Completion.Status)
		if d.Completion.Summary != "" {
			fmt.Fprintf(ctw, "Summary\t%s\n", d.Completion.Summary)
		}
		ctw.Flush()
	}

	if d.Cleanup.Status != "pending" {
		fmt.Fprintln(out, "\nCleanup")
		fmt.Fprintln(out, "--------------------------------")
		branch := "retained"
		if d.Cleanup.BranchDeleted {
			branch = "deleted"
		}
		fmt.Fprintf(out, "Worktree removed: %v\n", d.Cleanup.WorktreeRemoved)
		fmt.Fprintf(out, "Source branch: %s\n", branch)
	}

	if recommendation := deliveryRecommendation(d); recommendation != "" {
		fmt.Fprintf(out, "\nRecommended:\n%s\n", recommendation)
	}
}

func printDeliveryPrepared(cmd *cobra.Command, result delivery.PrepareResult) {
	out := cmd.OutOrStdout()
	fmt.Fprintln(out, "Delivery Prepared")
	fmt.Fprintln(out)
	printDeliverySummary(out, result.Delivery)
	printWarnings(out, result.Warnings)
}

func printDeliveryList(cmd *cobra.Command, deliveries []delivery.Delivery) {
	out := cmd.OutOrStdout()
	fmt.Fprintln(out, "Foundry Deliveries")
	fmt.Fprintln(out)
	if len(deliveries) == 0 {
		fmt.Fprintln(out, "No deliveries prepared yet. Run \"foundry delivery prepare <run>\".")
		return
	}
	tw := tabwriter.NewWriter(out, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "ID\tRUN\tTASK\tSTATUS\tTARGET\tCREATED")
	for _, d := range deliveries {
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\t%s\n", d.ID, d.RunID, d.TaskID, d.Status, d.Target.Branch, d.CreatedAt.Format("2006-01-02 15:04"))
	}
	tw.Flush()
}

func printDeliveryDetail(cmd *cobra.Command, d delivery.Delivery) {
	out := cmd.OutOrStdout()
	fmt.Fprintln(out, "Foundry Delivery")
	fmt.Fprintln(out)
	printDeliverySummary(out, d)
}

func printDeliveryValidation(cmd *cobra.Command, reports []delivery.ValidationReport, valid bool) {
	out := cmd.OutOrStdout()
	fmt.Fprintln(out, "Delivery Validation")
	fmt.Fprintln(out)
	for _, report := range reports {
		fmt.Fprintf(out, "%s: %s\n", report.DeliveryID, statusWord(report.Valid))
		for _, check := range report.Checks {
			mark := "ok"
			if !check.Passed {
				mark = "FAIL"
			}
			fmt.Fprintf(out, "  [%s] %s: %s\n", mark, check.Name, check.Detail)
		}
	}
	fmt.Fprintln(out)
	fmt.Fprintf(out, "Overall: %s\n", statusWord(valid))
}

func printDeliverySubmitted(cmd *cobra.Command, result delivery.SubmitResult) {
	out := cmd.OutOrStdout()
	fmt.Fprintf(out, "Delivery %s submitted\n\n", result.Delivery.ID)
	printDeliverySummary(out, result.Delivery)
	printWarnings(out, result.Warnings)
}

func printDeliveryApproved(cmd *cobra.Command, result delivery.ApproveResult) {
	out := cmd.OutOrStdout()
	fmt.Fprintf(out, "Delivery %s approved\n\n", result.Delivery.ID)
	printDeliverySummary(out, result.Delivery)
	printWarnings(out, result.Warnings)
}

func printDeliveryRejected(cmd *cobra.Command, result delivery.RejectResult) {
	out := cmd.OutOrStdout()
	fmt.Fprintf(out, "Delivery %s: changes requested\n\n", result.Delivery.ID)
	printDeliverySummary(out, result.Delivery)
	printWarnings(out, result.Warnings)
}

func printDeliveryIntegrated(cmd *cobra.Command, result delivery.IntegrateResult) {
	out := cmd.OutOrStdout()
	fmt.Fprintf(out, "Delivery %s integrated\n\n", result.Delivery.ID)
	printDeliverySummary(out, result.Delivery)
	printWarnings(out, result.Warnings)
}

func printDeliveryVerified(cmd *cobra.Command, result delivery.VerifyResult) {
	out := cmd.OutOrStdout()
	fmt.Fprintf(out, "Delivery %s verified\n\n", result.Delivery.ID)
	printDeliverySummary(out, result.Delivery)
	printWarnings(out, result.Warnings)
}

func printDeliveryCompleted(cmd *cobra.Command, result delivery.CompleteResult) {
	out := cmd.OutOrStdout()
	fmt.Fprintf(out, "Delivery %s completed\n\n", result.Delivery.ID)
	printDeliverySummary(out, result.Delivery)
	printWarnings(out, result.Warnings)
}

func printDeliveryCleaned(cmd *cobra.Command, result delivery.CleanupResult) {
	out := cmd.OutOrStdout()
	fmt.Fprintf(out, "Delivery %s cleaned\n\n", result.Delivery.ID)
	printDeliverySummary(out, result.Delivery)
	printWarnings(out, result.Warnings)
}

func printDeliveryFinalized(cmd *cobra.Command, result delivery.FinalizeResult) {
	out := cmd.OutOrStdout()
	fmt.Fprintln(out, "Delivery Finalization")
	fmt.Fprintln(out)
	for _, step := range result.Steps {
		mark := "!"
		switch step.Status {
		case "done", "already":
			mark = "✓"
		}
		if step.Detail != "" {
			fmt.Fprintf(out, "%s %s (%s): %s\n", mark, step.Name, step.Status, step.Detail)
		} else {
			fmt.Fprintf(out, "%s %s (%s)\n", mark, step.Name, step.Status)
		}
	}
	fmt.Fprintln(out)
	fmt.Fprintf(out, "Delivery %s: %s\n", result.Delivery.ID, result.Delivery.Status)
	printWarnings(out, result.Warnings)
}

func printDeliveryAborted(cmd *cobra.Command, result delivery.AbortResult) {
	out := cmd.OutOrStdout()
	fmt.Fprintf(out, "Delivery %s aborted\n\n", result.Delivery.ID)
	printDeliverySummary(out, result.Delivery)
	printWarnings(out, result.Warnings)
}
