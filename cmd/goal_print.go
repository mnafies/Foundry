package cmd

import (
	"fmt"
	"io"
	"text/tabwriter"

	"github.com/spf13/cobra"

	"github.com/mnafies/foundry/internal/goal"
	"github.com/mnafies/foundry/internal/task"
)

func printGoalCreated(cmd *cobra.Command, result goal.CreateResult) {
	out := cmd.OutOrStdout()
	fmt.Fprintln(out, "Goal Created")
	fmt.Fprintln(out)
	tw := tabwriter.NewWriter(out, 0, 0, 2, ' ', 0)
	fmt.Fprintf(tw, "ID\t%s\n", result.Goal.ID)
	fmt.Fprintf(tw, "Slug\t%s\n", result.Goal.Slug)
	fmt.Fprintf(tw, "Title\t%s\n", result.Goal.Title)
	fmt.Fprintf(tw, "Status\t%s\n", result.Goal.Status)
	fmt.Fprintf(tw, "Priority\t%s\n", result.Goal.Priority)
	fmt.Fprintf(tw, "Milestone\t%s\n", result.Goal.Timeframe.Milestone)
	fmt.Fprintf(tw, "Sprint\t%d\n", result.Goal.Timeframe.Sprint)
	tw.Flush()
	printWarnings(out, result.Warnings)
}

func printGoalList(cmd *cobra.Command, goals []goal.Goal, taskSvc *task.Service) {
	out := cmd.OutOrStdout()
	fmt.Fprintln(out, "Foundry Goals")
	fmt.Fprintln(out)
	if len(goals) == 0 {
		fmt.Fprintln(out, "No goals recorded yet. Run \"foundry goal create --title <title>\".")
		return
	}

	tw := tabwriter.NewWriter(out, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "ID\tTITLE\tSTATUS\tPRIORITY\tTASKS\tPROGRESS")
	for _, g := range goals {
		tasks, _ := taskSvc.Repository().ByGoal(g.ID)
		completed := 0
		for _, t := range tasks {
			if t.Status == task.StatusCompleted {
				completed++
			}
		}
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%d\t%d/%d\n", g.ID, g.Title, g.Status, g.Priority, len(tasks), completed, len(tasks))
	}
	tw.Flush()
}

func printGoalDetail(cmd *cobra.Command, g goal.Goal, tasks []task.Task) {
	out := cmd.OutOrStdout()
	fmt.Fprintf(out, "%s (%s)\n", g.Title, g.ID)
	fmt.Fprintf(out, "Slug: %s\n", g.Slug)
	fmt.Fprintf(out, "Status: %s\n", g.Status)
	fmt.Fprintf(out, "Priority: %s\n", g.Priority)
	if g.Description != "" {
		fmt.Fprintf(out, "\n%s\n", g.Description)
	}
	fmt.Fprintf(out, "\nOwner: %s", g.Owner.Type)
	if g.Owner.AgentID != "" {
		fmt.Fprintf(out, " (%s)", g.Owner.AgentID)
	}
	fmt.Fprintln(out)
	fmt.Fprintf(out, "Milestone: %s\n", g.Timeframe.Milestone)
	fmt.Fprintf(out, "Sprint: %d\n", g.Timeframe.Sprint)
	if g.Timeframe.TargetDate != nil {
		fmt.Fprintf(out, "Target date: %s\n", g.Timeframe.TargetDate.Format("2006-01-02"))
	}

	if len(g.SuccessCriteria) > 0 {
		fmt.Fprintln(out, "\nSuccess Criteria:")
		for _, c := range g.SuccessCriteria {
			fmt.Fprintf(out, "- %s\n", c)
		}
	}
	if len(g.Labels) > 0 {
		fmt.Fprintf(out, "\nLabels: %v\n", g.Labels)
	}

	completed := 0
	for _, t := range tasks {
		if t.Status == task.StatusCompleted {
			completed++
		}
	}
	fmt.Fprintf(out, "\nTasks: %d (%d completed)\n", len(tasks), completed)
	fmt.Fprintf(out, "\nCreated: %s\nUpdated: %s\n", g.CreatedAt.Format("2006-01-02"), g.UpdatedAt.Format("2006-01-02"))
}

func printGoalUpdated(cmd *cobra.Command, result goal.UpdateResult) {
	out := cmd.OutOrStdout()
	if len(result.Changes) == 0 {
		fmt.Fprintln(out, "No changes.")
		return
	}
	fmt.Fprintf(out, "Goal Updated (%v)\n", result.Changes)
	printWarnings(out, result.Warnings)
}

func printGoalClosed(cmd *cobra.Command, result goal.CloseResult) {
	out := cmd.OutOrStdout()
	fmt.Fprintf(out, "Goal %s: %s\n", result.Goal.Status, result.Goal.Title)
	if result.Unfinished > 0 {
		fmt.Fprintf(out, "%d task(s) were not completed.\n", result.Unfinished)
	}
	printWarnings(out, result.Warnings)
}

func printGoalValidation(cmd *cobra.Command, report goal.ValidationReport) {
	out := cmd.OutOrStdout()
	fmt.Fprintln(out, "Foundry Goal Validation")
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
		fmt.Fprintln(out, "Goals Valid")
	} else {
		fmt.Fprintln(out, "Goals Invalid")
	}
}

func printWarnings(out io.Writer, warnings []string) {
	if len(warnings) == 0 {
		return
	}
	fmt.Fprintln(out, "\nWarnings:")
	for _, w := range warnings {
		fmt.Fprintf(out, "- %s\n", w)
	}
}
