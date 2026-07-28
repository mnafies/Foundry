package goal

import (
	"fmt"
	"strings"
	"time"

	"github.com/mnafies/foundry/internal/agent"
	"github.com/mnafies/foundry/internal/clock"
	"github.com/mnafies/foundry/internal/id"
	"github.com/mnafies/foundry/internal/memory"
	"github.com/mnafies/foundry/internal/organization"
	"github.com/mnafies/foundry/internal/runtime"
	"github.com/mnafies/foundry/internal/state"
	"github.com/mnafies/foundry/internal/storage"
	"github.com/mnafies/foundry/internal/work"
)

// Options injects everything the service depends on, so goal behaviour is
// deterministic in tests.
type Options struct {
	Clock clock.Clock
	IDs   id.Generator
}

// Service is the goal application layer.
type Service struct {
	root  string
	repo  *Repository
	clock clock.Clock
	ids   id.Generator

	loadedRT *runtime.Runtime
}

// NewService builds the service for a project root.
func NewService(root string, opts Options) *Service {
	return &Service{
		root:  root,
		repo:  NewRepository(root),
		clock: clock.Or(opts.Clock),
		ids:   id.Or(opts.IDs),
	}
}

// Repository exposes the underlying repository, for callers that need paths.
func (s *Service) Repository() *Repository { return s.repo }

// Initialized reports whether this project has work management set up.
func (s *Service) Initialized() (bool, error) { return s.repo.Initialized() }

func (s *Service) runtime() (*runtime.Runtime, error) {
	if s.loadedRT != nil {
		return s.loadedRT, nil
	}
	rt, err := runtime.Open(s.root, runtime.LoadOptions{Clock: s.clock, IDs: s.ids})
	if err != nil {
		return nil, err
	}
	s.loadedRT = rt
	return rt, nil
}

// resolveOwner validates an owner agent reference against the project's
// organization, when one exists. A project without an organization can still
// create goals; it simply cannot assign an agent owner.
func (s *Service) resolveOwner(reference string) (agent.Agent, error) {
	orgService := organization.NewService(s.root, organization.Options{})
	initialized, err := orgService.Initialized()
	if err != nil {
		return agent.Agent{}, err
	}
	if !initialized {
		return agent.Agent{}, fmt.Errorf("%w: %q — no AI organization exists yet", ErrOwnerNotFound, reference)
	}
	snapshot, err := orgService.Load()
	if err != nil {
		return agent.Agent{}, err
	}
	found, ok := snapshot.Roster().Find(reference)
	if !ok {
		return agent.Agent{}, fmt.Errorf("%w: %q", ErrOwnerNotFound, reference)
	}
	if !found.Employed() {
		return agent.Agent{}, fmt.Errorf("%w: %q is %s", ErrOwnerNotFound, reference, found.Status)
	}
	return found, nil
}

// CreateOptions describes a new goal.
type CreateOptions struct {
	Title           string
	Slug            string
	Description     string
	Priority        string
	OwnerAgent      string
	Milestone       string
	Sprint          int
	TargetDate      string
	SuccessCriteria []string
	Labels          []string
	Draft           bool
}

// CreateResult reports a completed goal creation.
type CreateResult struct {
	Goal     Goal     `json:"goal"`
	File     string   `json:"file"`
	Warnings []string `json:"warnings"`
}

// Create adds a new strategic goal.
func (s *Service) Create(opts CreateOptions) (CreateResult, error) {
	cfg, err := s.repo.Ensure()
	if err != nil {
		return CreateResult{}, err
	}
	rt, err := s.runtime()
	if err != nil {
		return CreateResult{}, err
	}

	title := strings.TrimSpace(opts.Title)
	if title == "" {
		return CreateResult{}, fmt.Errorf("%w: title is required", ErrInvalidGoal)
	}

	slug := strings.TrimSpace(opts.Slug)
	if slug == "" {
		slug = Slugify(title)
	}
	if !ValidSlug(slug) {
		return CreateResult{}, fmt.Errorf("%w: slug %q may contain only lowercase letters, digits and hyphens",
			ErrInvalidGoal, slug)
	}
	taken, err := s.repo.SlugTaken(slug, "")
	if err != nil {
		return CreateResult{}, err
	}
	if taken {
		return CreateResult{}, fmt.Errorf("%w: %q is already used by an open goal; pass --slug", ErrDuplicateSlug, slug)
	}

	goals, err := s.repo.LoadAll()
	if err != nil {
		return CreateResult{}, err
	}
	var openCount int
	for _, g := range goals {
		if g.Open() {
			openCount++
		}
	}
	if openCount >= cfg.Limits.MaximumOpenGoals {
		return CreateResult{}, fmt.Errorf("%w: %d of %d open goals", ErrCapacityReached, openCount, cfg.Limits.MaximumOpenGoals)
	}
	if len(goals) >= work.HardCapGoals {
		return CreateResult{}, fmt.Errorf("%w: %d goals already recorded (hard cap %d)", ErrCapacityReached, len(goals), work.HardCapGoals)
	}

	now := s.clock.Now()
	g := New(s.ids.NewID(id.PrefixGoal), slug, title, now)
	g.Description = strings.TrimSpace(opts.Description)
	g.Status = StatusActive
	if opts.Draft {
		g.Status = StatusDraft
	}

	priority := strings.TrimSpace(opts.Priority)
	if priority == "" {
		priority = cfg.Defaults.Priority
	}
	parsedPriority, err := ParsePriority(priority)
	if err != nil {
		return CreateResult{}, err
	}
	g.Priority = parsedPriority

	result := CreateResult{Warnings: []string{}}

	if reference := strings.TrimSpace(opts.OwnerAgent); reference != "" {
		owner, err := s.resolveOwner(reference)
		if err != nil {
			return CreateResult{}, err
		}
		g.Owner = Owner{Type: OwnerAgent, AgentID: owner.ID}
	} else {
		g.Owner = Owner{Type: OwnerHuman}
	}

	milestone := strings.TrimSpace(opts.Milestone)
	if milestone == "" {
		milestone = rt.State.CurrentMilestone
	}
	sprint := opts.Sprint
	if sprint == 0 {
		sprint = rt.State.CurrentSprint
	}
	g.Timeframe = Timeframe{Milestone: milestone, Sprint: sprint}

	if raw := strings.TrimSpace(opts.TargetDate); raw != "" {
		target, err := time.Parse("2006-01-02", raw)
		if err != nil {
			return CreateResult{}, fmt.Errorf("%w: target date %q is not YYYY-MM-DD", ErrInvalidGoal, raw)
		}
		g.Timeframe.TargetDate = &target
	}

	g.SuccessCriteria = Merge(nil, opts.SuccessCriteria)
	g.Labels = Merge(nil, opts.Labels)

	if err := Validate(g); err != nil {
		return CreateResult{}, err
	}
	if err := s.repo.Save(g); err != nil {
		return CreateResult{}, err
	}

	result.Goal = g
	result.File = s.repo.File(g)

	s.syncCurrentGoal(rt, g)

	s.remember(rt, &result.Warnings, memory.Fact, memory.Input{
		Title:   fmt.Sprintf("%s goal created", g.Title),
		Content: fmt.Sprintf("%q was recorded as a %s-priority goal.", g.Title, g.Priority),
		Tags:    []string{"goal", string(g.Priority)},
		Source:  memory.SourceAgent,
	})
	return result, nil
}

// syncCurrentGoal updates state.yaml's free-text CurrentGoal to a newly
// created active goal's title, but only when doing so is unambiguously
// safe: the field is empty or still holds the generic placeholder every
// project starts with. A project that has already set a deliberate
// CurrentGoal keeps it — this sync must never clobber someone's own words.
func (s *Service) syncCurrentGoal(rt *runtime.Runtime, g Goal) {
	if rt == nil || g.Status != StatusActive {
		return
	}
	placeholder := state.Default(g.CreatedAt).CurrentGoal
	current := strings.TrimSpace(rt.State.CurrentGoal)
	if current != "" && current != placeholder {
		return
	}

	rt.State.CurrentGoal = g.Title
	rt.State.UpdatedAt = s.clock.Now().UTC()
	_ = storage.WriteYAML(rt.Paths.State, rt.State)
}

// remember writes a durable memory entry. A memory failure is reported as a
// warning: the goal change already succeeded.
func (s *Service) remember(rt *runtime.Runtime, warnings *[]string, category memory.Category, input memory.Input) {
	if rt == nil || rt.Memory == nil {
		return
	}
	if _, err := rt.Memory.Add(category, input); err != nil && warnings != nil {
		*warnings = append(*warnings, "memory entry not recorded: "+err.Error())
	}
}
