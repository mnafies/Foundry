package ui

import (
	"github.com/mnafies/foundry/internal/generator"
	"github.com/mnafies/foundry/internal/version"
)

// GeneratorPlan renders a dry run: what would be created, and nothing written.
func (p *Printer) GeneratorPlan(result generator.Result) {
	p.line("%s Project Plan %s", version.Name, p.dim(version.Version))

	p.projectFields(result)

	p.heading("Destination")
	p.line("%s", result.Project.Directory)

	p.heading("Files")
	p.line("%d files will be created", result.FilesCreated)
	p.line("%s", p.dim("plus the .foundry runtime and a git repository"))

	p.heading("Validation")
	p.checks(result.Checks)

	p.line("")
	p.line("%s", p.paint("Dry Run Complete", colorGreen))
	p.line("%s", p.dim("No files were written."))
}

// GeneratorResult renders a completed generation.
func (p *Printer) GeneratorResult(result generator.Result) {
	p.line("%s Project Generated %s", version.Name, p.dim(version.Version))

	p.projectFields(result)

	p.heading("Destination")
	p.line("%s", result.Project.Directory)

	p.heading("Generated")
	p.line("%d files", result.FilesCreated)
	p.line("%-16s %s", "Runtime", boolLabel(result.RuntimeInitialized))
	p.line("%-16s %s", "Git repository", boolLabel(result.GitInitialized))
	p.line("%-16s %s", "Initial commit", boolLabel(result.InitialCommitCreated))

	p.heading("Validation")
	p.checks(result.Checks)

	if len(result.Warnings) > 0 {
		p.heading("Notes")
		for _, warning := range result.Warnings {
			p.line("%s %s", p.paint(symbolWarn, colorYellow), warning)
		}
	}

	p.heading("Next")
	p.line("cd %s", result.Project.Directory)
	if result.Stack == string(generator.StackGoAPI) {
		p.line("make check")
	}
	p.line("foundry status")
	p.line("foundry resume --format markdown")

	p.line("")
	p.line("%s", p.paint("Project Ready", colorGreen))
}

func (p *Printer) projectFields(result generator.Result) {
	p.heading("Project")
	p.field("Name", result.Project.Name)
	p.field("Slug", result.Project.Slug)
	if result.Project.Module != "" {
		p.field("Module", result.Project.Module)
	}
	p.field("Stack", result.Stack)
	p.field("Deployment", result.Deployment)
	p.field("Provider", result.Provider)
	p.field("Orchestrator", result.Orchestrator)
	if result.Project.Branch != "" {
		p.field("Branch", result.Project.Branch)
	}
}

func (p *Printer) checks(checks []generator.Check) {
	width := columnFor(len(checks), func(i int) string { return checks[i].Name })

	for _, check := range checks {
		symbol := p.paint(symbolMissing, colorRed)
		switch {
		case check.Skipped:
			symbol = p.paint(symbolWarn, colorYellow)
		case check.OK:
			symbol = p.paint(symbolOK, colorGreen)
		}
		p.line("%s %-*s %s", symbol, width, check.Name, p.dim(check.Detail))
	}
}

func boolLabel(value bool) string {
	if value {
		return "yes"
	}
	return "no"
}
