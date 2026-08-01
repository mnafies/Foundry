package cmd

import (
	"fmt"
	"strings"
	"text/tabwriter"

	"github.com/spf13/cobra"

	"github.com/mnafies/foundry/internal/delivery"
	"github.com/mnafies/foundry/internal/run"
	"github.com/mnafies/foundry/internal/task"
)

func printTaskCreated(cmd *cobra.Command, result task.CreateResult) {
	out := cmd.OutOrStdout()
	fmt.Fprintln(out, "Task Created")
	fmt.Fprintln(out)
	tw := tabwriter.NewWriter(out, 0, 0, 2, ' ', 0)
	fmt.Fprintf(tw, "ID\t%s\n", result.Task.ID)
	fmt.Fprintf(tw, "Slug\t%s\n", result.Task.Slug)
	fmt.Fprintf(tw, "Title\t%s\n", result.Task.Title)
	fmt.Fprintf(tw, "Type\t%s\n", result.Task.Type)
	fmt.Fprintf(tw, "Status\t%s\n", result.Task.Status)
	fmt.Fprintf(tw, "Priority\t%s\n", result.Task.Priority)
	tw.Flush()
	printWarnings(out, result.Warnings)
}

func printTaskList(cmd *cobra.Command, tasks []task.Task) {
	out := cmd.OutOrStdout()
	fmt.Fprintln(out, "Foundry Tasks")
	fmt.Fprintln(out)
	if len(tasks) == 0 {
		fmt.Fprintln(out, "No tasks recorded yet. Run \"foundry task create --title <title>\".")
		return
	}
	tw := tabwriter.NewWriter(out, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "ID\tTITLE\tSTATUS\tASSIGNEE\tDEPENDS")
	for _, t := range tasks {
		assignee := "-"
		if len(t.Assignment.AgentIDs) > 0 {
			assignee = strings.Join(t.Assignment.AgentIDs, ",")
		}
		depends := "-"
		if len(t.Dependencies.Requires) > 0 {
			depends = fmt.Sprintf("%d", len(t.Dependencies.Requires))
		}
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\n", t.ID, t.Title, t.Status, assignee, depends)
	}
	tw.Flush()
}

func printTaskDetail(cmd *cobra.Command, result task.ShowResult, runs []run.Run, deliveries []delivery.Delivery) {
	out := cmd.OutOrStdout()
	t := result.Task
	fmt.Fprintf(out, "%s (%s)\n", t.Title, t.ID)
	fmt.Fprintf(out, "Slug: %s\n", t.Slug)
	if t.GoalID != "" {
		fmt.Fprintf(out, "Goal: %s\n", t.GoalID)
	}
	fmt.Fprintf(out, "Type: %s\n", t.Type)
	fmt.Fprintf(out, "Status: %s\n", t.Status)
	fmt.Fprintf(out, "Priority: %s\n", t.Priority)
	if t.Department != "" {
		fmt.Fprintf(out, "Department: %s\n", t.Department)
	}
	if t.Description != "" {
		fmt.Fprintf(out, "\n%s\n", t.Description)
	}

	fmt.Fprintln(out, "\nAssignees:")
	if len(t.Assignment.AgentIDs) == 0 {
		fmt.Fprintln(out, "- none")
	}
	for _, a := range t.Assignment.AgentIDs {
		fmt.Fprintf(out, "- %s\n", a)
	}

	fmt.Fprintln(out, "\nDependencies (requires):")
	if len(t.Dependencies.Requires) == 0 {
		fmt.Fprintln(out, "- none")
	}
	for _, d := range t.Dependencies.Requires {
		fmt.Fprintf(out, "- %s\n", d)
	}
	fmt.Fprintln(out, "\nBlocks:")
	if len(t.Dependencies.Blocks) == 0 {
		fmt.Fprintln(out, "- none")
	}
	for _, d := range t.Dependencies.Blocks {
		fmt.Fprintf(out, "- %s\n", d)
	}

	if len(t.AcceptanceCriteria) > 0 {
		fmt.Fprintln(out, "\nAcceptance Criteria:")
		for _, c := range t.AcceptanceCriteria {
			fmt.Fprintf(out, "- %s\n", c)
		}
	}

	fmt.Fprintf(out, "\nReview required: %v\n", t.Review.Required)
	if t.Review.Required {
		fmt.Fprintf(out, "Review status: %s\n", t.Review.Status)
		if t.Review.ReviewerAgentID != "" {
			fmt.Fprintf(out, "Reviewer: %s\n", t.Review.ReviewerAgentID)
		}
	}

	if t.Status == task.StatusBlocked {
		fmt.Fprintf(out, "\nBlocked: %s\n", t.Blocker.Reason)
	}
	if t.Status == task.StatusCompleted {
		fmt.Fprintf(out, "\nResult: %s\n", t.Result.Summary)
	}

	fmt.Fprintf(out, "\nReady to start: %v\n", result.Ready)
	for _, reason := range result.Reasons {
		fmt.Fprintf(out, "- %s\n", reason)
	}

	if len(runs) > 0 {
		latest := runs[0]
		var active *run.Run
		for i := range runs {
			if runs[i].Status.Active() {
				active = &runs[i]
				break
			}
		}
		fmt.Fprintln(out, "\nRuns:")
		fmt.Fprintf(out, "- Latest: %s (%s)\n", latest.ID, latest.Status)
		if active != nil {
			fmt.Fprintf(out, "- Active: %s (%s)\n", active.ID, active.Status)
		}
		if recommendation := runRecommendation(latest); recommendation != "" {
			fmt.Fprintf(out, "- Recommended: %s\n", recommendation)
		}
	}

	if len(deliveries) > 0 {
		latest := deliveries[0]
		fmt.Fprintln(out, "\nDelivery:")
		fmt.Fprintf(out, "- Latest: %s (%s)\n", latest.ID, latest.Status)
		if latest.Target.IntegrationCommit != "" {
			fmt.Fprintf(out, "- Integration commit: %s\n", latest.Target.IntegrationCommit)
		}
		if recommendation := deliveryRecommendation(latest); recommendation != "" {
			fmt.Fprintf(out, "- Recommended: %s\n", recommendation)
		}
	}
}

// runRecommendation suggests the next run command for a task's latest run,
// when its status calls for an operator decision.
func runRecommendation(latest run.Run) string {
	switch {
	case latest.Status == run.StatusPrepared:
		return fmt.Sprintf("foundry run start %s --approve", latest.ID)
	case run.EffectiveResumable(latest):
		// Covers failed, stopped, and a lifecycle-succeeded run whose
		// classified Outcome (intervention_required, no_changes) says the
		// work is not actually done yet — decided by the same resolver
		// "run resume" itself uses, so this recommendation is never wrong
		// about whether resuming would actually be accepted.
		return fmt.Sprintf("foundry run resume %s --approve", latest.ID)
	default:
		return ""
	}
}

func printTaskUpdated(cmd *cobra.Command, result task.UpdateResult) {
	out := cmd.OutOrStdout()
	if len(result.Changes) == 0 {
		fmt.Fprintln(out, "No changes.")
		return
	}
	fmt.Fprintf(out, "Task Updated (%v)\n", result.Changes)
	printWarnings(out, result.Warnings)
}

func printTaskAssigned(cmd *cobra.Command, result task.AssignResult) {
	out := cmd.OutOrStdout()
	fmt.Fprintf(out, "%s assigned to %v\n", result.Task.Title, result.Task.Assignment.AgentIDs)
	printWarnings(out, result.Warnings)
}

func printTaskUnassigned(cmd *cobra.Command, result task.UnassignResult) {
	out := cmd.OutOrStdout()
	fmt.Fprintf(out, "%s assignees: %v\n", result.Task.Title, result.Task.Assignment.AgentIDs)
	printWarnings(out, result.Warnings)
}

func printTaskStarted(cmd *cobra.Command, result task.StartResult) {
	out := cmd.OutOrStdout()
	fmt.Fprintf(out, "%s started\n", result.Task.Title)
	printWarnings(out, result.Warnings)
}

func printTaskCompleted(cmd *cobra.Command, result task.CompleteResult) {
	out := cmd.OutOrStdout()
	fmt.Fprintf(out, "%s completed: %s\n", result.Task.Title, result.Task.Result.Summary)
	printWarnings(out, result.Warnings)
}

func printTaskCancelled(cmd *cobra.Command, result task.CancelResult) {
	out := cmd.OutOrStdout()
	fmt.Fprintf(out, "%s cancelled\n", result.Task.Title)
	for _, dep := range result.BlockedDependents {
		fmt.Fprintf(out, "- %s is now blocked\n", dep.Title)
	}
	printWarnings(out, result.Warnings)
}

func printTaskValidation(cmd *cobra.Command, report task.ValidationReport) {
	out := cmd.OutOrStdout()
	fmt.Fprintln(out, "Foundry Task Validation")
	fmt.Fprintln(out)
	for _, check := range report.Checks {
		mark := "✓"
		if !check.OK {
			mark = "✗"
		}
		fmt.Fprintf(out, "%s %s\t%s\n", mark, check.Name, check.Detail)
	}
	fmt.Fprintln(out)
	if report.Valid() {
		fmt.Fprintln(out, "Tasks Valid")
	} else {
		fmt.Fprintln(out, "Tasks Invalid")
	}
}
