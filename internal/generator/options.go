// Package generator creates complete software projects from Foundry's
// embedded templates.
//
// Generation is staged: everything is rendered, initialized and validated in a
// temporary directory, and only a project that passes its own quality gates is
// moved to the destination. A failed generation leaves the destination exactly
// as it was.
package generator

import (
	"github.com/mnafies/foundry/internal/clock"
	"github.com/mnafies/foundry/internal/exec"
	"github.com/mnafies/foundry/internal/id"
	"github.com/mnafies/foundry/internal/template"
)

// Options is what the CLI hands the generator. Flags are translated into a
// Specification once, by BuildSpecification; nothing downstream reads these.
type Options struct {
	// Name is the project name as the operator typed it.
	Name string

	// Directory overrides where the project is created. Empty means a
	// directory named after the project, in WorkingDir.
	Directory string

	// Module is the Go module path. Empty derives a safe placeholder.
	Module string

	// Description is the one-line product description.
	Description string

	// Stack, Deployment, Provider and Orchestrator are the raw flag values;
	// empty means the documented default.
	Stack        string
	Deployment   string
	Provider     string
	Orchestrator string

	// NonInteractive forbids anything that would need a human answer.
	NonInteractive bool

	// DryRun plans the generation without touching the filesystem.
	DryRun bool

	// Force allows generating into a non-empty destination, replacing only
	// Foundry-generated files and backing up what it replaces.
	Force bool

	// NoGit is refused for this release: the runtime requires a repository.
	NoGit bool

	// WithOrch wires the ORCH execution backend into the generated project.
	// It is off by default: generation should not require an orchestrator to
	// be installed, and wiring one is a decision the project's owner makes.
	WithOrch bool

	// OrchAllowUnavailable records a degraded ORCH integration when ORCH is
	// not installed, instead of failing generation.
	OrchAllowUnavailable bool

	// NoOrganization skips creating the project's AI organization. The
	// project still works; "foundry org" commands stay unavailable until
	// "foundry org init" is run by hand.
	NoOrganization bool

	// WorkingDir is the directory relative paths resolve against.
	WorkingDir string

	// Clock, IDs, Exec and Templates are injected so generation is
	// deterministic and testable. Nil means the real thing.
	Clock     clock.Clock
	IDs       id.Generator
	Exec      exec.Executor
	Templates *template.Engine
}

func (o Options) clock() clock.Clock { return clock.Or(o.Clock) }

func (o Options) ids() id.Generator { return id.Or(o.IDs) }

func (o Options) executor() exec.Executor {
	if o.Exec == nil {
		return exec.System()
	}
	return o.Exec
}

func (o Options) templates() *template.Engine {
	if o.Templates == nil {
		return template.Embedded()
	}
	return o.Templates
}
