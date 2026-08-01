package ui

import (
	"github.com/mnafies/foundry/internal/memory"
	"github.com/mnafies/foundry/internal/runtime"
	"github.com/mnafies/foundry/internal/status"
	"github.com/mnafies/foundry/internal/version"
)

// RuntimeInit renders the outcome of "foundry runtime init".
func (p *Printer) RuntimeInit(result runtime.InitResult) {
	p.line("%s Runtime %s", version.Name, p.dim(version.Version))
	p.heading("Resources")

	width := columnFor(len(result.Resources), func(i int) string { return result.Resources[i].Path })
	for _, resource := range result.Resources {
		p.line("%s %-*s %s", p.actionSymbol(resource.Action), width, resource.Path, p.dim(string(resource.Action)))
	}

	p.heading("Summary")
	p.line("%d Created", result.Count(runtime.ActionCreated))
	p.line("%d Preserved", result.Count(runtime.ActionPreserved))
	if result.Forced {
		p.line("%d Replaced", result.Count(runtime.ActionReplaced))
	}
	if result.BackupDir != "" {
		p.line("Backups: %s", result.BackupDir)
	}

	p.line("")
	p.line("Project ID: %s", result.ProjectID)
	p.line("%s", p.paint("Runtime Ready", colorGreen))
}

// actionSymbol distinguishes generated content from content left alone.
func (p *Printer) actionSymbol(action runtime.Action) string {
	switch action {
	case runtime.ActionCreated:
		return p.paint(symbolOK, colorGreen)
	case runtime.ActionReplaced:
		return p.paint(symbolWarn, colorYellow)
	default:
		return p.dim(symbolKept)
	}
}

// RuntimeValidation renders the outcome of "foundry runtime validate".
func (p *Printer) RuntimeValidation(report runtime.ValidationReport) {
	p.line("%s Runtime Validation %s", version.Name, p.dim(version.Version))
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
		p.line("%s", p.paint("Runtime Valid", colorGreen))
		return
	}
	p.line("%s", p.paint("Runtime Invalid", colorRed))
}

// Status renders "foundry status".
func (p *Printer) Status(s status.Status) {
	p.line("%s Project Status %s", version.Name, p.dim(version.Version))

	p.heading("Project")
	p.field("Name", s.Project.Name)
	p.field("ID", s.Project.ID)
	p.field("Lifecycle", string(s.Project.Lifecycle))
	p.field("Phase", string(s.Project.Phase))
	p.field("Milestone", s.Project.Milestone)
	p.field("Sprint", itoa(s.Project.Sprint))

	p.heading("Goal")
	if s.Goal == "" {
		p.line("%s", p.dim("no goal set"))
	} else {
		p.line("%s", s.Goal)
	}

	p.heading("Tasks")
	p.line("%d Completed", s.Tasks.CompletedTasks)
	p.line("%d Active", s.Tasks.ActiveTasks)
	p.line("%d Blocked", s.Tasks.BlockedTasks)
	p.line("%d Total", s.Tasks.TotalTasks)

	p.heading("Runtime")
	width := columnFor(len(s.Runtime), func(i int) string { return s.Runtime[i].Name })
	for _, check := range s.Runtime {
		symbol := p.paint(symbolMissing, colorRed)
		if check.OK {
			symbol = p.paint(symbolOK, colorGreen)
		}
		p.line("%s %-*s %s", symbol, width, check.Name, p.dim(check.Detail))
	}

	p.heading("Organization")
	p.organization(s.Organization)

	p.heading("ORCH Integration")
	p.orchIntegration(s.Orch)

	p.heading("Work")
	p.work(s.Work)

	p.heading("Execution")
	p.execution(s.Execution)

	p.heading("Delivery")
	p.delivery(s.Delivery)

	p.heading("Providers")
	p.tools(s.Providers)

	p.heading("Orchestrator")
	p.tools([]status.Tool{s.Orchestrator})

	p.heading("Last Run")
	if s.LastRun.Status == "" || s.LastRun.Status == "never" {
		p.line("Never")
	} else {
		p.line("%s %s", s.LastRun.ID, s.LastRun.Status)
	}

	p.line("")
	if s.Ready {
		p.line("%s", p.paint("Ready", colorGreen))
		return
	}
	p.line("%s", p.paint("Not Ready", colorRed))
	for _, issue := range s.Issues {
		p.line("  %s %s", symbolMissing, issue)
	}
}

// organization renders the status view of the AI organization.
func (p *Printer) organization(org status.Organization) {
	switch {
	case !org.Initialized:
		p.line("%s %s", p.paint(symbolWarn, colorYellow), "Not initialized")
		p.line("Run: foundry org init")
		return
	case !org.Healthy:
		p.line("%s %s", p.paint(symbolMissing, colorRed), "Invalid")
		if org.Detail != "" {
			p.line("%s", p.dim(org.Detail))
		}
	default:
		p.line("%s %s", p.paint(symbolOK, colorGreen), "Initialized")
	}

	p.field("Name", org.Name)
	p.field("Agents", itoa(org.Agents)+" active")
	p.field("Departments", itoa(org.Departments))
	p.field("Review Policy", org.ReviewPolicy)
}

// orchIntegration renders the status view of the ORCH execution backend.
func (p *Printer) orchIntegration(orch status.OrchIntegration) {
	switch {
	case !orch.Initialized:
		p.line("%s %s", p.paint(symbolWarn, colorYellow), "Not initialized")
		p.line("Run: foundry orch init")
		return
	case !orch.Healthy:
		p.line("%s %s", p.paint(symbolMissing, colorRed), "Invalid")
		if orch.Detail != "" {
			p.line("%s", p.dim(orch.Detail))
		}
	default:
		p.line("%s %s", p.paint(symbolOK, colorGreen), "Initialized")
	}

	p.field("Status", orch.Status)
	p.field("Installed ORCH Version", installedVersionLabel(orch.InstalledVersion))
	if orch.SyncedVersion != "" {
		p.field("Last Synchronized ORCH Version", orch.SyncedVersion)
	}
	p.field("Teams", itoa(orch.Teams))
	p.field("Agents", itoa(orch.Agents))
	p.field("Drift", orch.Drift)
}

// work renders the status view of goals and tasks.
func (p *Printer) work(w status.Work) {
	switch {
	case !w.Initialized:
		p.line("%s %s", p.paint(symbolWarn, colorYellow), "Not initialized")
		p.line("Run: foundry goal create --title <title>")
		return
	case !w.Healthy:
		p.line("%s %s", p.paint(symbolMissing, colorRed), "Invalid")
		if w.Detail != "" {
			p.line("%s", p.dim(w.Detail))
		}
	default:
		p.line("%s %s", p.paint(symbolOK, colorGreen), "Initialized")
	}

	p.field("Goals", itoa(w.ActiveGoals)+" active")
	p.field("Tasks", itoa(w.TotalTasks)+" total")
	p.field("Ready", itoa(w.Ready))
	p.field("Assigned", itoa(w.Assigned))
	p.field("In Progress", itoa(w.InProgress))
	p.field("Blocked", itoa(w.Blocked))
	p.field("In Review", itoa(w.InReview))
	p.field("Completed", itoa(w.Completed))
	if w.LatestPlanID != "" {
		p.field("Latest Plan", w.LatestPlanID)
		p.field("Plan Status", w.PlanStatus)
	}
}

// execution renders the status view of controlled provider runs.
func (p *Printer) execution(e status.Execution) {
	switch {
	case !e.Initialized:
		p.line("%s %s", p.paint(symbolWarn, colorYellow), "No runs")
		p.line("Run: foundry run prepare <task>")
		return
	case !e.Healthy:
		p.line("%s %s", p.paint(symbolMissing, colorRed), "Invalid")
		if e.Detail != "" {
			p.line("%s", p.dim(e.Detail))
		}
	default:
		p.line("%s %s", p.paint(symbolOK, colorGreen), "Initialized")
	}

	p.field("Runs", itoa(e.Total)+" total")
	p.field("Prepared", itoa(e.Prepared))
	p.field("Running", itoa(e.Running))
	p.field("Succeeded", itoa(e.Succeeded))
	p.field("Intervention Required", itoa(e.InterventionRequired))
	p.field("No Changes", itoa(e.NoChanges))
	p.field("Failed", itoa(e.Failed))
	p.field("Cleaned", itoa(e.Cleaned))
	if e.LatestRunID != "" {
		p.field("Latest Run", e.LatestRunID)
		p.field("Latest Status", e.LatestStatus)
	}
}

// delivery renders the status view of the reviewed-delivery workflow.
func (p *Printer) delivery(d status.Delivery) {
	switch {
	case !d.Initialized:
		p.line("%s %s", p.paint(symbolWarn, colorYellow), "No deliveries")
		p.line("Prepare: foundry delivery prepare <run>")
		return
	case !d.Healthy:
		p.line("%s %s", p.paint(symbolMissing, colorRed), "Invalid")
		if d.Detail != "" {
			p.line("%s", p.dim(d.Detail))
		}
	default:
		p.line("%s %s", p.paint(symbolOK, colorGreen), "Initialized")
	}

	p.field("Deliveries", itoa(d.Total)+" total")
	p.field("Prepared", itoa(d.Prepared))
	p.field("In Review", itoa(d.InReview))
	p.field("Changes Requested", itoa(d.ChangesRequested))
	p.field("Approved", itoa(d.Approved))
	p.field("Integrated", itoa(d.Integrated))
	p.field("Verified", itoa(d.Verified))
	p.field("Completed", itoa(d.Completed))
	p.field("Cleaned", itoa(d.Cleaned))
	if d.LatestDeliveryID != "" {
		p.field("Latest Delivery", d.LatestDeliveryID)
		p.field("Latest Status", d.LatestStatus)
	}
}

func (p *Printer) tools(tools []status.Tool) {
	width := columnFor(len(tools), func(i int) string { return tools[i].Name })
	for _, tool := range tools {
		symbol, detail := p.paint(symbolMissing, colorRed), p.dim(labelMissing)
		if tool.Available {
			symbol = p.paint(symbolOK, colorGreen)
			detail = tool.Version
			if detail == "" {
				detail = p.dim(labelUnknown)
			}
		}
		p.line("%s %-*s %s", symbol, width, tool.Name, detail)
	}
}

// MemoryEntries renders "foundry memory list".
func (p *Printer) MemoryEntries(entries []memory.Entry) {
	if len(entries) == 0 {
		p.line("%s", p.dim("no memory entries recorded"))
		return
	}

	for i, entry := range entries {
		if i > 0 {
			p.line("")
		}
		p.line("%s %s", p.paint(string(entry.Category), colorGreen), entry.Title)
		p.line("  %s", entry.Content)
		p.line("  %s", p.dim(entryMeta(entry)))
	}
}

// MemoryAdded confirms a stored entry.
func (p *Printer) MemoryAdded(entry memory.Entry) {
	p.line("%s Remembered %s: %s", p.paint(symbolOK, colorGreen), entry.Category, entry.Title)
	p.line("  %s", p.dim(entryMeta(entry)))
}

func entryMeta(entry memory.Entry) string {
	meta := entry.ID + "  " + entry.CreatedAt.Format("2006-01-02 15:04:05Z") + "  source=" + entry.Source
	if len(entry.Tags) > 0 {
		meta += "  tags=" + join(entry.Tags, ",")
	}
	return meta
}

func (p *Printer) field(name, value string) {
	p.line("%-16s %s", name, value)
}
