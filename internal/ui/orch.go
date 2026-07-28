package ui

import (
	"fmt"

	"github.com/mnafies/foundry/internal/orchsync"
	"github.com/mnafies/foundry/internal/version"
)

// OrchInit renders "foundry orch init".
func (p *Printer) OrchInit(result orchsync.InitResult) {
	p.line("%s ORCH Integration %s", version.Name, p.dim(version.Version))

	p.heading("Resources")
	width := columnFor(len(result.Resources), func(i int) string { return result.Resources[i].Path })
	for _, resource := range result.Resources {
		symbol := p.dim(symbolKept)
		switch resource.Action {
		case orchsync.ActionCreated:
			symbol = p.paint(symbolOK, colorGreen)
		case orchsync.ActionReplaced:
			symbol = p.paint(symbolWarn, colorYellow)
		}
		p.line("%s %-*s %s", symbol, width, resource.Path, p.dim(resource.Action))
	}

	p.heading("Integration")
	p.field("Status", result.State.Status)
	p.field("ORCH Version", orNone(result.Capabilities.Version))
	p.field("Workspace", result.Config.Workspace.OrchDirectory)
	p.field("Direction", "Foundry → ORCH")
	if result.Workspace.Detail != "" {
		p.field("ORCH workspace", result.Workspace.Detail)
	}

	p.warnings(result.Warnings)

	p.line("")
	if result.State.Status == orchsync.StatusDegraded {
		p.line("%s", p.paint("Integration Degraded", colorYellow))
		return
	}
	p.line("%s", p.paint("Integration Ready", colorGreen))
}

// OrchPlan renders a synchronization plan.
func (p *Printer) OrchPlan(plan orchsync.Plan) {
	p.line("%s ORCH Synchronization Plan %s", version.Name, p.dim(version.Version))

	teams := filterOps(plan, true)
	agents := filterOps(plan, false)

	if len(teams) > 0 {
		p.heading("Teams")
		for _, operation := range teams {
			p.line("%s %s", p.opSymbol(operation.Type), operation.TargetName)
		}
	}
	if len(agents) > 0 {
		p.heading("Agents")
		for _, operation := range agents {
			label := operation.TargetName
			if operation.Adapter != "" {
				label += " (" + operation.Adapter + ")"
			}
			p.line("%s %s %s", p.opSymbol(operation.Type), label, p.dim(operation.Reason))
			if operation.Guidance != "" {
				p.line("    %s", p.dim(operation.Guidance))
			}
		}
	}

	p.heading("Summary")
	p.line("%d Create", plan.Summary.Create)
	p.line("%d Update", plan.Summary.Update)
	p.line("%d Preserve", plan.Summary.Preserve)
	p.line("%d Skip", plan.Summary.Skip)
	p.line("%d Conflict", plan.Summary.Conflict)

	p.line("")
	p.field("Plan", plan.ID)
	p.line("")
	if plan.HasConflicts() {
		p.line("%s", p.paint("Plan Blocked", colorRed))
		p.line("%s", p.dim("resolve the conflicts above, then run \"foundry orch plan\" again"))
		return
	}
	p.line("%s", p.paint("Plan Ready", colorGreen))
	if plan.Summary.Create+plan.Summary.Update > 0 {
		p.line("%s", p.dim("apply it with \"foundry orch sync --approve\""))
	}
}

func (p *Printer) opSymbol(operation string) string {
	switch operation {
	case orchsync.OpCreateTeam, orchsync.OpCreateAgent:
		return p.paint("+", colorGreen)
	case orchsync.OpUpdateTeam, orchsync.OpUpdateAgent, orchsync.OpDisableAgent:
		return p.paint("~", colorYellow)
	case orchsync.OpConflict:
		return p.paint(symbolMissing, colorRed)
	default:
		return p.dim("=")
	}
}

func filterOps(plan orchsync.Plan, teams bool) []orchsync.Operation {
	var out []orchsync.Operation
	for _, operation := range plan.Operations {
		isTeam := operation.Type == orchsync.OpCreateTeam ||
			operation.Type == orchsync.OpUpdateTeam ||
			operation.Type == orchsync.OpPreserveTeam
		if isTeam == teams {
			out = append(out, operation)
		}
	}
	return out
}

// OrchSync renders a completed synchronization.
func (p *Printer) OrchSync(result orchsync.SyncResult) {
	title := "ORCH Synchronization"
	if result.DryRun {
		title += " (dry run)"
	}
	p.line("%s %s %s", version.Name, title, p.dim(version.Version))
	p.line("")

	for _, operation := range result.Operations {
		symbol := p.dim("=")
		switch operation.Status {
		case orchsync.ResultApplied:
			symbol = p.paint(symbolOK, colorGreen)
		case orchsync.ResultFailed:
			symbol = p.paint(symbolMissing, colorRed)
		}
		p.line("%s %s %s", symbol, operation.Name, p.dim(operation.Detail))
	}

	p.heading("Summary")
	p.line("%d Applied", result.Applied)
	p.line("%d Skipped", result.Skipped)
	p.line("%d Failed", result.Failed)
	if result.Snapshot != "" {
		p.field("Snapshot", result.Snapshot)
	}

	p.warnings(result.Warnings)

	p.line("")
	switch {
	case result.DryRun:
		p.line("%s", p.paint("Dry Run Complete", colorGreen))
		p.line("%s", p.dim("nothing was written to ORCH"))
	case result.Failed > 0:
		p.line("%s", p.paint("Partially Synchronized", colorYellow))
	default:
		p.line("%s", p.paint("ORCH Synchronized", colorGreen))
	}
}

// OrchStatus renders "foundry orch status".
func (p *Printer) OrchStatus(summary orchsync.StatusSummary) {
	p.line("%s ORCH Status %s", version.Name, p.dim(version.Version))

	p.heading("Integration")
	if !summary.Initialized {
		p.line("%s %s", p.paint(symbolWarn, colorYellow), "Not initialized")
		p.line("Run: foundry orch init")
		return
	}
	p.line("%s %s", p.paint(symbolOK, colorGreen), "Initialized")
	p.field("Status", summary.Status)
	p.field("Last Synchronized ORCH Version", orNone(summary.OrchVersion))
	p.field("Installed ORCH Version", installedVersionLabel(summary.InstalledVersion))
	p.field("Workspace", summary.Workspace)
	p.field("Direction", "Foundry → ORCH")

	p.heading("Synchronization")
	p.field("Last Plan", orNone(summary.LastPlanID))
	p.field("Last Sync", orNone(summary.LastSyncID))
	p.field("Teams", fmt.Sprintf("%d synchronized", summary.Teams))
	p.field("Agents", fmt.Sprintf("%d synchronized", summary.Agents))
	p.field("Drift", orNone(summary.Drift))

	if summary.Capabilities.Available {
		p.heading("Capabilities")
		p.capability("Teams", summary.Capabilities.Teams)
		p.capability("Agents", summary.Capabilities.Agents)
		p.capability("Provider adapters", len(summary.Capabilities.Adapters) > 0)
		p.line("%s Goals available but unused", p.paint(symbolWarn, colorYellow))
		p.line("%s Tasks available but unused", p.paint(symbolWarn, colorYellow))
	}

	if summary.Detail != "" {
		p.line("")
		p.line("%s", p.dim(summary.Detail))
	}

	p.line("")
	switch summary.Status {
	case orchsync.StatusSynchronized, orchsync.StatusReady:
		p.line("%s", p.paint("Ready", colorGreen))
	case orchsync.StatusInvalid, orchsync.StatusConflict:
		p.line("%s", p.paint("Not Ready", colorRed))
	default:
		p.line("%s", p.paint(titleCase(summary.Status), colorYellow))
	}
}

func (p *Printer) capability(name string, ok bool) {
	symbol := p.paint(symbolMissing, colorRed)
	if ok {
		symbol = p.paint(symbolOK, colorGreen)
	}
	p.line("%s %s", symbol, name)
}

// OrchDiff renders drift.
func (p *Printer) OrchDiff(diff orchsync.Diff) {
	p.line("%s ORCH Drift %s", version.Name, p.dim(version.Version))
	p.line("")

	if len(diff.Entries) == 0 {
		p.line("%s %s", p.paint(symbolOK, colorGreen), "Foundry and ORCH agree")
		p.line("")
		p.line("%s", p.paint("In Sync", colorGreen))
		return
	}

	width := columnFor(len(diff.Entries), func(i int) string { return diff.Entries[i].Name })
	for _, entry := range diff.Entries {
		p.line("%s %-*s %-16s %s", p.dim(entry.Kind), width, entry.Name, entry.Status, p.dim(entry.Detail))
	}

	p.heading("Summary")
	p.line("%d Foundry change(s)", diff.FoundryChanges)
	p.line("%d ORCH change(s)", diff.OrchChanges)

	p.line("")
	p.line("%s", p.paint(titleCase(diff.Status), colorYellow))
	p.line("%s", p.dim("drift is reported, never resolved automatically; run \"foundry orch plan\" to decide"))
}

// OrchAgents renders the agent mapping table.
func (p *Printer) OrchAgents(rows []orchsync.AgentMapping) {
	p.line("%s ORCH Agent Mappings %s", version.Name, p.dim(version.Version))
	p.line("")

	if len(rows) == 0 {
		p.line("%s", p.dim("no agents mapped yet — run \"foundry orch plan\" then \"foundry orch sync --approve\""))
		return
	}

	nameWidth := columnFor(len(rows), func(i int) string { return rows[i].FoundryAgentSlug })
	orchWidth := columnFor(len(rows), func(i int) string { return orNone(rows[i].OrchAgentName) })
	teamWidth := columnFor(len(rows), func(i int) string { return rows[i].Team })

	p.line("%-*s %-9s %-*s %-*s %s", nameWidth, "FOUNDRY AGENT", "PROVIDER",
		orchWidth, "ORCH AGENT", teamWidth, "TEAM", "STATUS")
	for _, row := range rows {
		p.line("%-*s %-9s %-*s %-*s %s", nameWidth, row.FoundryAgentSlug, row.Provider,
			orchWidth, orNone(row.OrchAgentName), teamWidth, row.Team, row.SyncStatus)
	}
}

// OrchTeams renders the team mapping table.
func (p *Printer) OrchTeams(rows []orchsync.TeamMapping) {
	p.line("%s ORCH Team Mappings %s", version.Name, p.dim(version.Version))
	p.line("")

	if len(rows) == 0 {
		p.line("%s", p.dim("no teams mapped yet — run \"foundry orch plan\" then \"foundry orch sync --approve\""))
		return
	}

	deptWidth := columnFor(len(rows), func(i int) string { return rows[i].FoundryDepartmentSlug })
	teamWidth := columnFor(len(rows), func(i int) string { return orNone(rows[i].OrchTeamName) })

	p.line("%-*s %-*s %s", deptWidth, "FOUNDRY DEPARTMENT", teamWidth, "ORCH TEAM", "STATUS")
	for _, row := range rows {
		p.line("%-*s %-*s %s", deptWidth, row.FoundryDepartmentSlug, teamWidth, orNone(row.OrchTeamName), row.SyncStatus)
	}
}

// OrchValidation renders "foundry orch validate".
func (p *Printer) OrchValidation(report orchsync.ValidationReport) {
	p.line("%s ORCH Validation %s", version.Name, p.dim(version.Version))
	p.line("")

	width := columnFor(len(report.Checks), func(i int) string { return report.Checks[i].Name })
	for _, check := range report.Checks {
		symbol := p.paint(symbolMissing, colorRed)
		if check.OK {
			symbol = p.paint(symbolOK, colorGreen)
		}
		p.line("%s %-*s %s", symbol, width, check.Name, p.dim(check.Detail))
	}

	p.line("")
	if report.Valid() {
		p.line("%s", p.paint("ORCH Integration Valid", colorGreen))
		return
	}
	p.line("%s", p.paint("ORCH Integration Invalid", colorRed))
}

func orNone(value string) string {
	if value == "" {
		return "none"
	}
	return value
}

// installedVersionLabel renders the currently-detected ORCH version, or an
// explicit "unavailable" — distinct from "none" — when detection was not
// attempted or did not succeed, so it never reads like the synchronized
// version repeated by omission.
func installedVersionLabel(value string) string {
	if value == "" {
		return "unavailable"
	}
	return value
}

func titleCase(value string) string {
	if value == "" {
		return "Unknown"
	}
	runes := []rune(value)
	if runes[0] >= 'a' && runes[0] <= 'z' {
		runes[0] -= 'a' - 'A'
	}
	return string(runes)
}
