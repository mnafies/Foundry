package cmd

import (
	"fmt"
	"text/tabwriter"

	"github.com/spf13/cobra"

	"github.com/mnafies/foundry/internal/workplan"
)

func printPlanList(cmd *cobra.Command, service *workplan.Service, root string, plans []workplan.Plan) {
	out := cmd.OutOrStdout()
	fmt.Fprintln(out, "Foundry Execution Plans")
	fmt.Fprintln(out)
	if len(plans) == 0 {
		fmt.Fprintln(out, "No plans recorded yet. Run \"foundry plan create --goal <goal>\".")
		return
	}

	tw := tabwriter.NewWriter(out, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "ID\tNAME\tGOAL\tSTATUS\tSTALE")
	for _, p := range plans {
		stale, _ := service.Stale(p)
		title := goalTitle(root, p.GoalID)
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\n", p.ID, p.Name, title, p.Status, yesNoPlan(stale))
	}
	tw.Flush()
}

func printPlanValidation(cmd *cobra.Command, report workplan.ValidationReport) {
	out := cmd.OutOrStdout()
	for _, check := range report.Checks {
		mark := "✓"
		if !check.OK {
			mark = "✗"
		}
		fmt.Fprintf(out, "%s %s\t%s\n", mark, check.Name, check.Detail)
	}
	fmt.Fprintln(out)
	switch {
	case !report.Valid():
		fmt.Fprintln(out, "Plan Invalid")
	case report.Stale:
		fmt.Fprintln(out, "Plan Valid but Stale")
	default:
		fmt.Fprintln(out, "Plan Valid")
	}
}

func yesNoPlan(v bool) string {
	if v {
		return "yes"
	}
	return "no"
}
