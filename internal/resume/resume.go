// Package resume turns a project runtime into a briefing an AI engineer can
// read at the start of a session, instead of reading the whole repository.
//
// The package separates gathering from rendering: Build produces a typed
// Briefing, and the renderers in this package turn it into terminal text,
// Markdown or JSON.
package resume

import (
	"context"
	"errors"
	"fmt"

	"github.com/mnafies/foundry/internal/constitution"
	"github.com/mnafies/foundry/internal/exec"
	"github.com/mnafies/foundry/internal/git"
	"github.com/mnafies/foundry/internal/memory"
	"github.com/mnafies/foundry/internal/orchsync"
	"github.com/mnafies/foundry/internal/organization"
	"github.com/mnafies/foundry/internal/runtime"
	"github.com/mnafies/foundry/internal/status"
)

// ErrUnsupportedFormat reports an unknown --format value.
var ErrUnsupportedFormat = errors.New("unsupported output format")

// Format selects a rendering.
type Format string

// Supported output formats.
const (
	FormatTerminal Format = "terminal"
	FormatMarkdown Format = "markdown"
	FormatJSON     Format = "json"
)

// Formats lists every supported format.
func Formats() []Format { return []Format{FormatTerminal, FormatMarkdown, FormatJSON} }

// ParseFormat validates a format supplied on the command line.
func ParseFormat(s string) (Format, error) {
	for _, format := range Formats() {
		if Format(s) == format {
			return format, nil
		}
	}
	return "", fmt.Errorf("%w: %q (want terminal, markdown or json)", ErrUnsupportedFormat, s)
}

// MaxRules caps how much of the constitution a briefing carries, keeping the
// context useful rather than exhaustive.
const MaxRules = 20

// MaxEntriesPerCategory caps how many memories a briefing carries per category.
const MaxEntriesPerCategory = 10

// Briefing is the typed, stable shape of a resume. It is the schema of
// "foundry resume --format json".
type Briefing struct {
	Version      int          `json:"version"`
	Project      Project      `json:"project"`
	State        State        `json:"state"`
	Git          git.Info     `json:"git"`
	Context      string       `json:"context"`
	Decisions    []Item       `json:"decisions"`
	Facts        []Item       `json:"facts"`
	Lessons      []Item       `json:"lessons"`
	Rules        []string     `json:"operational_rules"`
	Organization Organization `json:"organization"`
	Orch         Orch         `json:"orch"`
	Work         Work         `json:"work"`
	Execution    Execution    `json:"execution"`
	Delivery     Delivery     `json:"delivery"`
	Runtime      Runtime      `json:"runtime"`
	NextStep     string       `json:"recommended_next_action"`
}

// Project identifies the project being resumed.
type Project struct {
	Name        string `json:"name"`
	ID          string `json:"id"`
	Description string `json:"description"`
	Repository  string `json:"repository,omitempty"`
}

// State is where the project stands.
type State struct {
	Lifecycle string `json:"lifecycle"`
	Phase     string `json:"phase"`
	Milestone string `json:"milestone"`
	Sprint    int    `json:"sprint"`
	Goal      string `json:"goal"`
}

// Item is one memory entry, flattened for the briefing.
type Item struct {
	ID      string   `json:"id"`
	Title   string   `json:"title"`
	Content string   `json:"content"`
	Tags    []string `json:"tags,omitempty"`
}

// Organization is the AI organization a session is joining.
//
// A new session needs to know who else is working on this project, what they
// are for, and what the review policy is — otherwise it behaves like the only
// engineer in the company.
type Organization struct {
	Initialized    bool         `json:"initialized"`
	Name           string       `json:"name,omitempty"`
	ActiveAgents   int          `json:"active_agents"`
	ReviewRequired bool         `json:"review_required"`
	Team           []TeamMember `json:"team,omitempty"`
	Detail         string       `json:"detail,omitempty"`
}

// TeamMember is one AI engineer in the briefing.
type TeamMember struct {
	Name       string `json:"name"`
	Role       string `json:"role"`
	Provider   string `json:"provider"`
	Manager    string `json:"manager,omitempty"`
	Department string `json:"department,omitempty"`
}

// Orch is the execution backend a session can drive.
type Orch struct {
	Initialized bool   `json:"initialized"`
	Status      string `json:"status"`

	// InstalledVersion is the ORCH version currently detected on this host;
	// SyncedVersion is the version this integration was last synchronized
	// against. The two are reported separately and never conflated — an
	// installed upgrade does not retroactively change what was actually
	// synced, and a session must be able to tell "what's here" from "what we
	// last talked to" at a glance.
	InstalledVersion string `json:"installed_orch_version,omitempty"`
	SyncedVersion    string `json:"synced_orch_version,omitempty"`

	Teams    int           `json:"teams_synchronized"`
	Agents   int           `json:"agents_synchronized"`
	Drift    string        `json:"drift"`
	Mappings []OrchMapping `json:"execution_mapping,omitempty"`
	Detail   string        `json:"detail,omitempty"`
}

// OrchMapping is one Foundry agent's execution route.
type OrchMapping struct {
	Agent    string `json:"agent"`
	Provider string `json:"provider"`
	Team     string `json:"team"`
}

// Runtime reports the engines available to the session.
type Runtime struct {
	Providers    []status.Tool `json:"providers"`
	Orchestrator status.Tool   `json:"orchestrator"`
	Ready        bool          `json:"ready"`
}

// Options injects everything gathering depends on.
type Options struct {
	// Exec backs Git inspection and provider detection.
	Exec exec.Executor

	// Status supplies the provider/orchestrator detection.
	Status status.Options

	// CommitLimit bounds how much history the briefing carries.
	CommitLimit int
}

// Build gathers a briefing from a loaded runtime.
//
// It refuses a nil runtime: a briefing assembled from an unreadable project
// would mislead the very session it is meant to orient.
func Build(ctx context.Context, rt *runtime.Runtime, validation runtime.ValidationReport, opts Options) (Briefing, error) {
	if rt == nil {
		return Briefing{}, fmt.Errorf("%w: cannot brief an unreadable project", runtime.ErrNotInitialized)
	}
	if opts.Exec == nil {
		opts.Exec = exec.System()
	}
	if opts.CommitLimit <= 0 {
		opts.CommitLimit = git.DefaultCommitLimit
	}
	if opts.Status.Exec == nil {
		opts.Status.Exec = opts.Exec
	}

	current := status.Build(ctx, rt, validation, opts.Status)
	entries, err := rt.Memory.LoadAll()
	if err != nil {
		return Briefing{}, err
	}
	work := describeWork(rt)

	return Briefing{
		Version: rt.Config.Version,
		Project: Project{
			Name:        rt.Project.Name,
			ID:          rt.Project.ID,
			Description: describeProject(rt),
			Repository:  rt.Project.Repository.Remote,
		},
		State: State{
			Lifecycle: string(rt.State.Lifecycle),
			Phase:     string(rt.State.Phase),
			Milestone: rt.State.CurrentMilestone,
			Sprint:    rt.State.CurrentSprint,
			Goal:      rt.State.CurrentGoal,
		},
		Git:          git.NewInspector(opts.Exec, rt.Layout.Root).Inspect(ctx, opts.CommitLimit),
		Context:      rt.Context,
		Decisions:    items(entries[memory.Decision]),
		Facts:        items(entries[memory.Fact]),
		Lessons:      items(entries[memory.Lesson]),
		Rules:        constitution.Rules(rt.Constitution, MaxRules),
		Organization: describeOrganization(ctx, rt, opts),
		Orch:         describeOrch(ctx, rt, opts, current.Orchestrator.Version),
		Work:         work,
		Execution:    describeExecution(rt),
		Delivery:     describeDelivery(rt),
		Runtime: Runtime{
			Providers:    current.Providers,
			Orchestrator: current.Orchestrator,
			Ready:        current.Ready,
		},
		NextStep: nextStep(current, rt, work),
	}, nil
}

// describeOrganization gathers the organization for a briefing.
//
// An absent organization is reported plainly; a malformed one refuses to be
// summarised, because a briefing that invents a team is worse than one that
// says it cannot read the file.
func describeOrganization(ctx context.Context, rt *runtime.Runtime, opts Options) Organization {
	service := organization.NewService(rt.Layout.Root, organization.Options{Exec: opts.Exec})

	initialized, err := service.Initialized()
	if err != nil {
		return Organization{Detail: err.Error()}
	}
	if !initialized {
		return Organization{}
	}

	snapshot, err := service.Load()
	if err != nil {
		return Organization{Initialized: true, Detail: "organization files could not be read: " + err.Error()}
	}
	if report := service.Validate(ctx); !report.Valid() {
		return Organization{
			Initialized: true,
			Name:        snapshot.Organization.Organization.Name,
			Detail:      "organization is invalid: " + report.FirstFailure(),
		}
	}

	out := Organization{
		Initialized:    true,
		Name:           snapshot.Organization.Organization.Name,
		ReviewRequired: snapshot.Organization.Policies.RequireReview,
	}

	roster := snapshot.Roster()
	for _, a := range snapshot.ActiveAgents() {
		member := TeamMember{
			Name:       a.Name,
			Role:       a.Role,
			Provider:   a.Provider.Display(),
			Department: snapshot.Departments.Name(a.Department),
		}
		if a.ReportsTo != "" {
			if manager, ok := roster.ByID(a.ReportsTo); ok {
				member.Manager = manager.Name
			}
		}
		out.Team = append(out.Team, member)
	}
	out.ActiveAgents = len(out.Team)
	return out
}

// describeOrch gathers the ORCH integration for a briefing.
//
// A malformed integration refuses to be summarised: a briefing that claims an
// execution backend it cannot read would send a session to the wrong place.
// describeOrch gathers the ORCH integration for a briefing. installedVersion
// is the already-detected currently-installed ORCH version (from the
// Orchestrator tool check status.Build already performed), passed in rather
// than re-probed here — assembling a briefing must not spawn a second "orch
// --version" call to answer a question already asked.
func describeOrch(ctx context.Context, rt *runtime.Runtime, opts Options, installedVersion string) Orch {
	service := orchsync.NewService(rt.Layout.Root, orchsync.Options{Exec: opts.Exec})

	summary, err := service.Status(ctx, false)
	if err != nil {
		return Orch{Detail: "orch integration could not be read: " + err.Error()}
	}
	if !summary.Initialized {
		return Orch{}
	}
	if summary.Status == orchsync.StatusInvalid {
		return Orch{Initialized: true, Status: summary.Status,
			Detail: "orch integration is invalid: " + summary.Detail}
	}

	out := Orch{
		Initialized:      true,
		Status:           summary.Status,
		InstalledVersion: installedVersion,
		SyncedVersion:    summary.OrchVersion,
		Teams:            summary.Teams,
		Agents:           summary.Agents,
		Drift:            summary.Drift,
	}

	mappings, err := service.Repository().LoadMappings()
	if err != nil {
		return Orch{Initialized: true, Status: summary.Status,
			Detail: "orch mappings could not be read: " + err.Error()}
	}
	for _, mapping := range mappings.Agents {
		if mapping.SyncStatus != orchsync.MappingSynced {
			continue
		}
		out.Mappings = append(out.Mappings, OrchMapping{
			Agent: mapping.OrchAgentName, Provider: mapping.Provider, Team: mapping.Team,
		})
	}
	return out
}

func describeProject(rt *runtime.Runtime) string {
	if rt.State.CurrentGoal != "" {
		return rt.State.CurrentGoal
	}
	return rt.Project.Name
}

// nextStep is a recommendation, not an instruction: it points the session at
// the most useful thing given what Foundry can currently see. Once goals and
// tasks exist, they are the authoritative source for this recommendation;
// the free-text state.CurrentGoal is only a fallback for projects that
// predate work management.
func nextStep(current status.Status, rt *runtime.Runtime, work Work) string {
	switch {
	case len(current.Issues) > 0:
		return "Resolve the reported runtime issues before starting work: " + current.Issues[0]
	case work.Initialized:
		for _, item := range work.ActiveWork {
			if item.Status == "blocked" {
				return fmt.Sprintf("Unblock %q, then continue: %s", item.Title, item.Detail)
			}
		}
		for _, item := range work.ActiveWork {
			if item.Status == "in_progress" {
				return fmt.Sprintf("Continue %q.", item.Title)
			}
		}
		for _, item := range work.ActiveWork {
			if item.Status == "assigned" {
				return fmt.Sprintf("Start %q: \"foundry task start\".", item.Title)
			}
		}
		if len(work.Goals) > 0 {
			return fmt.Sprintf("Start the next ready task toward %q.", work.Goals[0].Title)
		}
		return "Create the first goal: \"foundry goal create --title <title>\"."
	case rt.State.Progress.BlockedTasks > 0:
		return "Unblock the blocked work, then continue the current goal."
	case rt.State.CurrentGoal != "":
		return "Continue implementing the current goal: " + rt.State.CurrentGoal
	default:
		return "Set a current goal in .foundry/state.yaml, then begin work."
	}
}

func items(entries []memory.Entry) []Item {
	out := make([]Item, 0, len(entries))
	for i, entry := range entries {
		if i >= MaxEntriesPerCategory {
			break
		}
		out = append(out, Item{
			ID:      entry.ID,
			Title:   entry.Title,
			Content: entry.Content,
			Tags:    entry.Tags,
		})
	}
	return out
}
