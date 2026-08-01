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
	"github.com/mnafies/foundry/internal/orchsync"
	"github.com/mnafies/foundry/internal/organization"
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
	Organization Organization    `json:"organization"`
	Orch         OrchIntegration `json:"orch"`
	Work         Work            `json:"work"`
	Execution    Execution       `json:"execution"`
	Delivery     Delivery        `json:"delivery"`
	Providers    []Tool          `json:"providers"`
	Orchestrator Tool            `json:"orchestrator"`
	LastRun      LastRun         `json:"last_run"`
	Ready        bool            `json:"ready"`
	Issues       []string        `json:"issues,omitempty"`
}

// Organization summarises the project's AI organization.
//
// It is an optional runtime extension: a project without one is reported as
// uninitialized, which is a state, not a fault. A corrupt one is a fault, and
// says so.
type Organization struct {
	Initialized  bool   `json:"initialized"`
	Healthy      bool   `json:"healthy"`
	Name         string `json:"name,omitempty"`
	Agents       int    `json:"active_agents"`
	Departments  int    `json:"departments"`
	ReviewPolicy string `json:"review_policy,omitempty"`
	Detail       string `json:"detail,omitempty"`
}

// OrchIntegration summarises the ORCH execution backend.
//
// Like the organization it is an optional extension: absence is a state, not a
// fault. A corrupt integration is a fault and says so.
type OrchIntegration struct {
	Initialized bool   `json:"initialized"`
	Healthy     bool   `json:"healthy"`
	Status      string `json:"status"`

	// InstalledVersion is the ORCH version detected on this host right now
	// (the same detection "foundry doctor" and the Orchestrator tool entry
	// use). SyncedVersion is the version this integration was last
	// synchronized against, recorded in state at sync time. The two are
	// reported separately and never conflated: an installed upgrade does not
	// retroactively change what was actually synced.
	InstalledVersion string `json:"installed_version,omitempty"`
	SyncedVersion    string `json:"synced_version,omitempty"`

	Teams  int    `json:"teams"`
	Agents int    `json:"agents"`
	Drift  string `json:"drift"`
	Detail string `json:"detail,omitempty"`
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

	// Organization supplies the organization summary. Nil inspects the
	// project's own organization directory.
	Organization *Organization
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

	// The orchestrator tool check already detects the ORCH binary actually
	// installed on this host; describeOrch reuses that result as the
	// integration's "installed version" rather than probing a second time.
	orchestrator := first(detect(ctx, []doctor.Checker{opts.Orchestrator}))

	status := Status{
		Runtime:      validation.Checks,
		Organization: describeOrganization(ctx, rt, opts),
		Orch:         describeOrch(ctx, rt, opts, orchestrator.Version),
		Work:         describeWork(rt),
		Execution:    describeExecution(rt),
		Delivery:     describeDelivery(rt),
		Providers:    detect(ctx, opts.Providers),
		Orchestrator: orchestrator,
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
		// Work management, once it exists, is the authoritative source for
		// task counts: state.yaml's Progress is a plain summary an operator
		// could hand-edit, while goal/task files are validated records.
		if status.Work.Initialized && status.Work.Healthy {
			status.Tasks.TotalTasks = status.Work.TotalTasks
			status.Tasks.CompletedTasks = status.Work.Completed
			status.Tasks.ActiveTasks = status.Work.ActiveCount()
			status.Tasks.BlockedTasks = status.Work.Blocked
		}
		status.LastRun = LastRun{ID: rt.State.LastRun.ID, Status: rt.State.LastRun.Status}
	} else {
		status.LastRun = LastRun{Status: state.RunNever}
	}

	status.Issues = issues(rt, validation, status.Providers)
	status.Issues = append(status.Issues, organizationIssues(status.Organization)...)
	status.Issues = append(status.Issues, orchIssues(status.Orch)...)
	status.Issues = append(status.Issues, workIssues(status.Work)...)
	status.Issues = append(status.Issues, executionIssues(status.Execution)...)
	status.Issues = append(status.Issues, deliveryIssues(status.Delivery)...)
	status.Ready = len(status.Issues) == 0
	return status
}

// describeOrganization summarises the project's AI organization for status.
func describeOrganization(ctx context.Context, rt *runtime.Runtime, opts Options) Organization {
	if opts.Organization != nil {
		return *opts.Organization
	}
	if rt == nil {
		return Organization{}
	}

	service := organization.NewService(rt.Layout.Root, organization.Options{Exec: opts.Exec})
	initialized, err := service.Initialized()
	if err != nil {
		return Organization{Detail: err.Error()}
	}
	if !initialized {
		return Organization{Detail: "run: foundry org init"}
	}

	snapshot, err := service.Load()
	if err != nil {
		// An organization that exists but cannot be read is a fault worth
		// reporting, not a missing feature.
		return Organization{Initialized: true, Detail: err.Error()}
	}
	report := service.Validate(ctx)
	summary := Organization{
		Initialized:  true,
		Healthy:      report.Valid(),
		Name:         snapshot.Organization.Organization.Name,
		Agents:       len(snapshot.ActiveAgents()),
		Departments:  len(snapshot.Departments.Departments),
		ReviewPolicy: reviewPolicy(snapshot.Organization.Policies.RequireReview),
	}
	if !report.Valid() {
		summary.Detail = report.FirstFailure()
	}
	return summary
}

func reviewPolicy(required bool) string {
	if required {
		return "required"
	}
	return "optional"
}

// describeOrch summarises the ORCH integration for status.
// describeOrch summarises the project's ORCH integration for status.
// installedVersion is the already-detected currently-installed ORCH
// version (from the Orchestrator tool check in Build), passed in rather
// than re-probed here — reading status must not spawn a second "orch
// --version" call to answer a question Build already asked.
func describeOrch(ctx context.Context, rt *runtime.Runtime, opts Options, installedVersion string) OrchIntegration {
	if rt == nil {
		return OrchIntegration{}
	}

	service := orchsync.NewService(rt.Layout.Root, orchsync.Options{Exec: opts.Exec})
	summary, err := service.Status(ctx, false)
	if err != nil {
		return OrchIntegration{Detail: err.Error()}
	}
	if !summary.Initialized {
		return OrchIntegration{Status: summary.Status, Detail: "run: foundry orch init"}
	}

	return OrchIntegration{
		Initialized:      true,
		Healthy:          summary.Status != orchsync.StatusInvalid,
		Status:           summary.Status,
		InstalledVersion: installedVersion,
		SyncedVersion:    summary.OrchVersion,
		Teams:            summary.Teams,
		Agents:           summary.Agents,
		Drift:            summary.Drift,
		Detail:           summary.Detail,
	}
}

// orchIssues reports an integration that exists but is broken. An absent
// integration is never an issue: ORCH is optional.
func orchIssues(summary OrchIntegration) []string {
	if summary.Initialized && !summary.Healthy {
		detail := summary.Detail
		if detail == "" {
			detail = "orch integration is invalid"
		}
		return []string{"orch: " + detail}
	}
	return nil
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

// organizationIssues reports an organization that exists but is broken. An
// absent organization is never an issue: it is an optional extension.
func organizationIssues(summary Organization) []string {
	if summary.Initialized && !summary.Healthy {
		detail := summary.Detail
		if detail == "" {
			detail = "organization is invalid"
		}
		return []string{"organization: " + detail}
	}
	return nil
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
