package cmd

import (
	"fmt"
	"io"
	"text/tabwriter"

	"github.com/spf13/cobra"

	"github.com/mnafies/foundry/internal/delivery"
	"github.com/mnafies/foundry/internal/run"
)

func printRunPrepared(cmd *cobra.Command, result run.PrepareResult) {
	out := cmd.OutOrStdout()
	fmt.Fprintln(out, "Run Prepared")
	fmt.Fprintln(out)
	printRunSummary(out, result.Run)
	fmt.Fprintf(out, "\nNext: foundry run show %s, then foundry run start %s --approve\n", result.Run.ID, result.Run.ID)
	printWarnings(out, result.Warnings)
}

func printRunStarted(cmd *cobra.Command, result run.StartResult) {
	out := cmd.OutOrStdout()
	fmt.Fprintf(out, "Run %s\n\n", displayStatus(result.Run))
	printRunSummary(out, result.Run)
	fmt.Fprintf(out, "\nNext: foundry run evidence %s, foundry run validate %s\n", result.Run.ID, result.Run.ID)
	printWarnings(out, result.Warnings)
}

func printRunStatus(cmd *cobra.Command, view run.StatusView) {
	out := cmd.OutOrStdout()
	fmt.Fprintln(out, "Run Status")
	fmt.Fprintln(out)
	printRunSummary(out, view.Run)
	if view.ProcessNote != "" {
		fmt.Fprintf(out, "\nNote: %s\n", view.ProcessNote)
	}
}

func printRunList(cmd *cobra.Command, runs []run.Run) {
	out := cmd.OutOrStdout()
	fmt.Fprintln(out, "Foundry Runs")
	fmt.Fprintln(out)
	if len(runs) == 0 {
		fmt.Fprintln(out, "No runs prepared yet. Run \"foundry run prepare <task>\".")
		return
	}
	tw := tabwriter.NewWriter(out, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "ID\tTASK\tSTATUS\tPROVIDER\tCREATED")
	for _, r := range runs {
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\n", r.ID, r.TaskID, displayStatus(r), r.Execution.Provider, r.CreatedAt.Format("2006-01-02 15:04"))
	}
	tw.Flush()
}

func printRunDetail(cmd *cobra.Command, r run.Run, deliveries []delivery.Delivery) {
	out := cmd.OutOrStdout()
	fmt.Fprintf(out, "Run %s\n\n", r.ID)
	printRunSummary(out, r)
	if len(deliveries) > 0 {
		latest := deliveries[0]
		fmt.Fprintln(out, "\nDelivery:")
		fmt.Fprintf(out, "- ID: %s\n", latest.ID)
		fmt.Fprintf(out, "- Status: %s\n", latest.Status)
		fmt.Fprintf(out, "- Target: %s\n", latest.Target.Branch)
		if latest.Target.IntegrationCommit != "" {
			fmt.Fprintf(out, "- Integration commit: %s\n", latest.Target.IntegrationCommit)
		}
	}
}

func printRunLogs(cmd *cobra.Command, result run.LogsResult) {
	out := cmd.OutOrStdout()
	if result.Stdout != "" {
		fmt.Fprintln(out, "--- stdout ---")
		fmt.Fprintln(out, result.Stdout)
	}
	if result.Stderr != "" {
		fmt.Fprintln(out, "--- stderr ---")
		fmt.Fprintln(out, result.Stderr)
	}
	if result.Stdout == "" && result.Stderr == "" {
		fmt.Fprintln(out, "(no output captured yet)")
	}
}

func printRunStopped(cmd *cobra.Command, result run.StopResult) {
	out := cmd.OutOrStdout()
	fmt.Fprintf(out, "Run %s stopped\n", result.Run.ID)
	printWarnings(out, result.Warnings)
}

func printRunEvidence(cmd *cobra.Command, ev run.Evidence) {
	out := cmd.OutOrStdout()
	fmt.Fprintln(out, "Run Evidence")
	fmt.Fprintln(out)
	tw := tabwriter.NewWriter(out, 0, 0, 2, ' ', 0)
	fmt.Fprintf(tw, "Run\t%s\n", ev.RunID)
	fmt.Fprintf(tw, "Task\t%s\n", ev.TaskID)
	fmt.Fprintf(tw, "Base Commit\t%s\n", ev.BaseCommit)
	fmt.Fprintf(tw, "Head Commit\t%s\n", ev.HeadCommit)
	fmt.Fprintf(tw, "Changed Files\t%d\n", len(ev.ChangedFiles))
	fmt.Fprintf(tw, "Commits\t%d\n", len(ev.Commits))
	if ev.ExitCode != nil {
		fmt.Fprintf(tw, "Exit Code\t%d\n", *ev.ExitCode)
	}
	fmt.Fprintf(tw, "Tests Recorded\t%d\n", len(ev.Tests))
	tw.Flush()
	if ev.DiffStat != "" {
		fmt.Fprintln(out)
		fmt.Fprintln(out, ev.DiffStat)
	}
}

func printRunValidation(cmd *cobra.Command, reports []run.ValidationReport, valid bool) {
	out := cmd.OutOrStdout()
	fmt.Fprintln(out, "Run Validation")
	fmt.Fprintln(out)
	for _, report := range reports {
		fmt.Fprintf(out, "%s: %s\n", report.RunID, statusWord(report.Valid))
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

func statusWord(valid bool) string {
	if valid {
		return "valid"
	}
	return "invalid"
}

func printRunCleaned(cmd *cobra.Command, result run.CleanupResult) {
	out := cmd.OutOrStdout()
	fmt.Fprintf(out, "Run %s cleaned up\n", result.Run.ID)
	printWarnings(out, result.Warnings)
}

// displayStatus is what "run status"/"run show" print as a run's Status.
// It is a thin wrapper over the package's own canonical resolver
// (run.EffectiveStatus) — every display path goes through the same
// function so it can never disagree with resume eligibility or
// reconciliation about what a run's status actually is.
func displayStatus(r run.Run) string {
	return run.EffectiveStatus(r)
}

func printRunSummary(out io.Writer, r run.Run) {
	tw := tabwriter.NewWriter(out, 0, 0, 2, ' ', 0)
	fmt.Fprintf(tw, "ID\t%s\n", r.ID)
	fmt.Fprintf(tw, "Task\t%s\n", r.TaskID)
	fmt.Fprintf(tw, "Status\t%s\n", displayStatus(r))
	// Work Outcome is shown as its own line, distinct from Status: a
	// cleaned-up run's Status is "cleaned" (what Foundry did to the run),
	// while its Outcome ("succeeded", from before cleanup) is still the
	// audit-relevant record of what the work amounted to. Neither is
	// allowed to overwrite the other.
	if r.Result.Outcome != "" {
		fmt.Fprintf(tw, "Work Outcome\t%s\n", r.Result.Outcome)
	}
	fmt.Fprintf(tw, "Agent\t%s (%s)\n", r.Agent.Slug, r.Agent.Provider)
	fmt.Fprintf(tw, "Branch\t%s\n", r.Git.Branch)
	if r.Status == run.StatusCleaned {
		fmt.Fprintf(tw, "Worktree\tremoved\n")
	} else {
		fmt.Fprintf(tw, "Worktree\t%s\n", r.Git.Worktree)
	}
	if r.Execution.PID != nil {
		fmt.Fprintf(tw, "PID\t%d\n", *r.Execution.PID)
	}
	if r.Execution.ExitCode != nil {
		fmt.Fprintf(tw, "Process Exit\t%d\n", *r.Execution.ExitCode)
	}
	if r.Result.Outcome != "" {
		fmt.Fprintf(tw, "Changed Files\t%d\n", len(r.Result.ChangedFiles))
		acceptance := r.Result.Acceptance
		if acceptance == "" {
			acceptance = run.AcceptanceUnverified
		}
		fmt.Fprintf(tw, "Acceptance\t%s\n", acceptance)
	}
	if r.Result.InterventionReason != "" {
		fmt.Fprintf(tw, "Reason\t%s\n", r.Result.InterventionReason)
	} else if r.Result.Outcome == run.OutcomeNoChanges && r.Result.Summary != "" {
		fmt.Fprintf(tw, "Reason\t%s\n", r.Result.Summary)
	}
	tw.Flush()

	if recommendation := runRecommendation(r); recommendation != "" {
		fmt.Fprintf(out, "\nRecommended:\n%s\n", recommendation)
	}
}
