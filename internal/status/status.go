// Package status answers "where does this project stand, and can Foundry act
// on it right now?".
//
// It composes a loaded runtime with host detection borrowed from the doctor
// engine; it performs no detection of its own and reads no files.
package status

import (
	"context"

	"github.com/mnafies/foundry/internal/doctor"
	"github.com/mnafies/foundry/internal/exec"
	"github.com/mnafies/foundry/internal/runtime"
	"github.com/mnafies/foundry/internal/state"
)

// Tool is the availability of one external tool.
type Tool struct {
	Name      string `json:"name"`
	Available bool   `json:"available"`
	Version   string `json:"version,omitempty"`
}

// Status is the full picture presented by "foundry status".
type Status struct {
	Project      Project         `json:"project"`
	Goal         string          `json:"goal"`
	Tasks        state.Progress  `json:"tasks"`
	Runtime      []runtime.Check `json:"runtime"`
	Providers    []Tool          `json:"providers"`
	Orchestrator Tool            `json:"orchestrator"`
	LastRun      LastRun         `json:"last_run"`
	Ready        bool            `json:"ready"`
	Issues       []string        `json:"issues,omitempty"`
}

// Project identifies the project and its position.
type Project struct {
	Name      string          `json:"name"`
	ID        string          `json:"id"`
	Lifecycle state.Lifecycle `json:"lifecycle"`
	Phase     state.Phase     `json:"phase"`
	Milestone string          `json:"milestone"`
	Sprint    int             `json:"sprint"`
}

// LastRun summarises the most recent orchestrated run.
type LastRun struct {
	ID     string          `json:"id"`
	Status state.RunStatus `json:"status"`
}

// Options injects the detection used to judge readiness.
type Options struct {
	// Providers are the AI engineer checkers. Defaults to the doctor's set.
	Providers []doctor.Checker

	// Orchestrator is the ORCH checker. Defaults to the doctor's.
	Orchestrator doctor.Checker

	// Exec backs the default checkers.
	Exec exec.Executor
}

func (o Options) resolved() Options {
	if o.Exec == nil {
		o.Exec = exec.System()
	}
	if o.Providers == nil {
		o.Providers = doctor.ProviderCheckers(o.Exec)
	}
	if o.Orchestrator == nil {
		o.Orchestrator = doctor.NewOrchChecker(o.Exec)
	}
	return o
}

// Build assembles the status of a loaded runtime.
//
// rt may be nil when the runtime could not be loaded: the status is then
// degraded rather than absent, so an operator still sees what is wrong and
// which engines are available.
func Build(ctx context.Context, rt *runtime.Runtime, validation runtime.ValidationReport, opts Options) Status {
	opts = opts.resolved()

	status := Status{
		Runtime:      validation.Checks,
		Providers:    detect(ctx, opts.Providers),
		Orchestrator: first(detect(ctx, []doctor.Checker{opts.Orchestrator})),
	}

	if rt != nil {
		status.Project = Project{
			Name:      rt.Project.Name,
			ID:        rt.Project.ID,
			Lifecycle: rt.State.Lifecycle,
			Phase:     rt.State.Phase,
			Milestone: rt.State.CurrentMilestone,
			Sprint:    rt.State.CurrentSprint,
		}
		status.Goal = rt.State.CurrentGoal
		status.Tasks = rt.State.Progress
		status.LastRun = LastRun{ID: rt.State.LastRun.ID, Status: rt.State.LastRun.Status}
	} else {
		status.LastRun = LastRun{Status: state.RunNever}
	}

	status.Issues = issues(rt, validation, status.Providers)
	status.Ready = len(status.Issues) == 0
	return status
}

// issues lists everything standing between this machine and useful work.
//
// Readiness needs a valid runtime, a loadable project state and at least one AI
// engineer. ORCH is recommended, never required: Foundry can drive a single
// provider without an orchestrator.
func issues(rt *runtime.Runtime, validation runtime.ValidationReport, providers []Tool) []string {
	var issues []string

	for _, failure := range validation.Failures() {
		issues = append(issues, failure.Name+": "+failure.Detail)
	}
	if rt == nil && len(issues) == 0 {
		issues = append(issues, "project runtime could not be loaded")
	}
	if !anyAvailable(providers) {
		issues = append(issues, "no AI provider available (install Claude Code, Codex or Gemini)")
	}
	return issues
}

func detect(ctx context.Context, checkers []doctor.Checker) []Tool {
	report := doctor.NewRunner(checkers).Run(ctx)

	var tools []Tool
	for _, section := range report.Sections {
		for _, result := range section.Results {
			tools = append(tools, Tool{
				Name:      result.Name,
				Available: result.Found,
				Version:   result.Version,
			})
		}
	}
	return tools
}

func anyAvailable(tools []Tool) bool {
	for _, tool := range tools {
		if tool.Available {
			return true
		}
	}
	return false
}

func first(tools []Tool) Tool {
	if len(tools) == 0 {
		return Tool{}
	}
	return tools[0]
}
