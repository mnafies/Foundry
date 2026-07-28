package ui

import (
	"fmt"

	"github.com/mnafies/foundry/internal/agent"
	"github.com/mnafies/foundry/internal/organization"
	"github.com/mnafies/foundry/internal/version"
)

// OrganizationInit renders the outcome of "foundry org init".
func (p *Printer) OrganizationInit(result organization.InitResult) {
	p.line("%s AI Organization %s", version.Name, p.dim(version.Version))

	p.heading("Resources")
	width := columnFor(len(result.Resources), func(i int) string { return result.Resources[i].Path })
	for _, resource := range result.Resources {
		symbol := p.dim(symbolKept)
		switch resource.Action {
		case organization.ActionCreated:
			symbol = p.paint(symbolOK, colorGreen)
		case organization.ActionReplaced:
			symbol = p.paint(symbolWarn, colorYellow)
		}
		p.line("%s %-*s %s", symbol, width, resource.Path, p.dim(string(resource.Action)))
	}

	meta := result.Organization.Organization
	p.heading("Organization")
	p.field("Name", meta.Name)
	p.field("Mission", meta.Mission)
	p.field("Default Provider", string(result.Organization.Policies.DefaultProvider))
	p.field("Maximum Agents", itoa(result.Organization.Policies.MaxActiveAgents))

	if result.CTO != nil {
		p.field("CTO", fmt.Sprintf("%s (%s)", result.CTO.Name, result.CTO.Provider.Display()))
	}
	if result.BackupDir != "" {
		p.field("Backups", result.BackupDir)
	}

	p.warnings(result.Warnings)

	p.line("")
	p.line("%s", p.paint("Organization Ready", colorGreen))
}

// AgentHired renders a completed hire.
func (p *Printer) AgentHired(result organization.HireResult) {
	hired := result.Agent

	p.line("%s", p.paint("AI Engineer Hired", colorGreen))

	p.heading("Agent")
	p.field("ID", hired.ID)
	p.field("Name", hired.Name)
	p.field("Slug", hired.Slug)
	p.field("Role", hired.Role)
	p.field("Department", hired.Department)
	p.field("Provider", hired.Provider.Display())
	p.field("Status", string(hired.Status))

	manager := "none"
	if result.Manager != nil {
		manager = fmt.Sprintf("%s (%s)", result.Manager.Name, result.Manager.ID)
	}
	p.field("Reports To", manager)

	if len(hired.Capabilities) > 0 {
		p.heading("Capabilities")
		for _, capability := range hired.Capabilities {
			p.line("%s", capability)
		}
	}

	p.warnings(result.Warnings)
}

// Agents renders "foundry org list".
func (p *Printer) Agents(agents []agent.Agent, departments organization.DepartmentFile) {
	p.line("%s AI Engineers %s", version.Name, p.dim(version.Version))
	p.line("")

	if len(agents) == 0 {
		p.line("%s", p.dim("no agents hired yet — run \"foundry org hire <role>\""))
		return
	}

	idWidth := columnFor(len(agents), func(i int) string { return agents[i].ID })
	nameWidth := columnFor(len(agents), func(i int) string { return agents[i].Name })
	roleWidth := columnFor(len(agents), func(i int) string { return agents[i].Role })
	deptWidth := columnFor(len(agents), func(i int) string { return departments.Name(agents[i].Department) })

	p.line("%-*s %-*s %-*s %-*s %-8s %s",
		idWidth, "ID", nameWidth, "NAME", roleWidth, "ROLE", deptWidth, "DEPARTMENT", "PROVIDER", "STATUS")
	p.line("%s", rule(idWidth+nameWidth+roleWidth+deptWidth+20))

	var active, inactive int
	for _, a := range agents {
		if a.Counts() {
			active++
		} else {
			inactive++
		}
		p.line("%-*s %-*s %-*s %-*s %-8s %s",
			idWidth, a.ID, nameWidth, a.Name, roleWidth, a.Role,
			deptWidth, departments.Name(a.Department), a.Provider, p.statusLabel(a.Status))
	}

	p.line("")
	p.line("%d Active", active)
	p.line("%d Not active", inactive)
}

// AgentDetail renders "foundry org show".
func (p *Printer) AgentDetail(detail organization.Detail) {
	a := detail.Agent

	p.line("%s %s", a.Name, p.dim("("+a.ID+")"))

	p.heading("Identity")
	p.field("Slug", a.Slug)
	p.field("Role", fmt.Sprintf("%s (%s)", detail.RoleName, a.Role))
	p.field("Department", detail.DepartmentName)
	p.field("Provider", a.Provider.Display())
	p.field("Adapter", string(a.Adapter))
	p.field("Status", p.statusLabel(a.Status))
	p.field("File", detail.File)

	manager := "none — reports to the founder"
	if detail.Manager != nil {
		manager = fmt.Sprintf("%s (%s)", detail.Manager.Name, detail.Manager.ID)
	}
	p.field("Reports To", manager)

	if a.Mission != "" {
		p.heading("Mission")
		p.line("%s", a.Mission)
	}
	p.list("Responsibilities", a.Responsibilities)
	p.list("Capabilities", a.Capabilities)

	p.heading("Direct Reports")
	if len(detail.DirectReports) == 0 {
		p.line("%s", p.dim("none"))
	}
	for _, report := range detail.DirectReports {
		p.line("%s (%s) %s", report.Name, report.Role, p.dim(string(report.Status)))
	}

	p.heading("Working Rules")
	p.field("Require tests", yesNo(a.WorkingRules.RequireTests))
	p.field("Require review", yesNo(a.WorkingRules.RequireReview))
	p.field("Direct main changes", yesNo(a.WorkingRules.AllowDirectMainChanges))

	p.heading("Timestamps")
	p.field("Created", a.CreatedAt.Format("2006-01-02 15:04:05Z"))
	p.field("Updated", a.UpdatedAt.Format("2006-01-02 15:04:05Z"))
}

// AgentUpdated renders "foundry org update".
func (p *Printer) AgentUpdated(result organization.UpdateResult) {
	if len(result.Changes) == 0 {
		p.line("%s", p.dim("nothing to change"))
		return
	}

	p.line("%s", p.paint("Agent Updated", colorGreen))
	p.heading("Agent")
	p.field("ID", result.Agent.ID)
	p.field("Name", result.Agent.Name)
	p.field("Provider", result.Agent.Provider.Display())
	p.field("Status", p.statusLabel(result.Agent.Status))

	p.heading("Changes")
	for _, change := range result.Changes {
		p.line("%s %s", p.paint(symbolOK, colorGreen), change)
	}

	p.warnings(result.Warnings)
}

// AgentTerminated renders "foundry org fire".
func (p *Printer) AgentTerminated(result organization.TerminateResult) {
	p.line("%s", p.paint("Agent Terminated", colorYellow))

	p.heading("Agent")
	p.field("ID", result.Agent.ID)
	p.field("Name", result.Agent.Name)
	p.field("Status", string(result.Agent.Status))
	p.field("File", p.dim("preserved for history"))

	if len(result.Reassigned) > 0 {
		p.heading("Reassigned Reports")
		for _, report := range result.Reassigned {
			target := "the founder"
			if report.ReportsTo != "" {
				target = report.ReportsTo
			}
			p.line("%s → %s", report.Name, target)
		}
	}

	p.warnings(result.Warnings)
}

// OrganizationValidation renders "foundry org validate".
func (p *Printer) OrganizationValidation(report organization.ValidationReport) {
	p.line("%s Organization Validation %s", version.Name, p.dim(version.Version))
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
		p.line("%s", p.paint("Organization Valid", colorGreen))
		return
	}
	p.line("%s", p.paint("Organization Invalid", colorRed))
}

// OrganizationChart renders a prepared chart.
func (p *Printer) OrganizationChart(rendered string) {
	p.line("%s", rendered)
}

func (p *Printer) statusLabel(status agent.Status) string {
	switch status {
	case agent.StatusActive:
		return p.paint(string(status), colorGreen)
	case agent.StatusTerminated:
		return p.paint(string(status), colorRed)
	default:
		return p.paint(string(status), colorYellow)
	}
}

func (p *Printer) list(title string, values []string) {
	if len(values) == 0 {
		return
	}
	p.heading(title)
	for _, value := range values {
		p.line("%s", value)
	}
}

func (p *Printer) warnings(warnings []string) {
	if len(warnings) == 0 {
		return
	}
	p.heading("Notes")
	for _, warning := range warnings {
		p.line("%s %s", p.paint(symbolWarn, colorYellow), warning)
	}
}

func rule(width int) string {
	if width < ruleWidth {
		width = ruleWidth
	}
	return repeat("-", width)
}

func yesNo(value bool) string {
	if value {
		return "yes"
	}
	return "no"
}
