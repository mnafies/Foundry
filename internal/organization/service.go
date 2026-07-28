package organization

import (
	"context"
	"fmt"
	"strings"

	"github.com/mnafies/foundry/internal/agent"
	"github.com/mnafies/foundry/internal/clock"
	"github.com/mnafies/foundry/internal/department"
	"github.com/mnafies/foundry/internal/exec"
	"github.com/mnafies/foundry/internal/id"
	"github.com/mnafies/foundry/internal/memory"
	"github.com/mnafies/foundry/internal/role"
	"github.com/mnafies/foundry/internal/runtime"
)

// Options injects everything the service depends on, so organization
// behaviour is deterministic in tests: no wall clock, no random identifiers,
// no dependence on which providers the developer happens to have installed.
type Options struct {
	Clock clock.Clock
	IDs   id.Generator
	Exec  exec.Executor

	// Availability overrides host detection. Nil detects the real machine.
	Availability Availability
}

// Service is the organization's application layer. Commands call it; it owns
// validation, persistence order and the durable record of what happened.
type Service struct {
	root  string
	repo  *Repository
	clock clock.Clock
	ids   id.Generator
	exec  exec.Executor

	availability Availability
	loadedRT     *runtime.Runtime
}

// NewService builds the service for a project root.
func NewService(root string, opts Options) *Service {
	e := opts.Exec
	if e == nil {
		e = exec.System()
	}
	return &Service{
		root:         root,
		repo:         NewRepository(root),
		clock:        clock.Or(opts.Clock),
		ids:          id.Or(opts.IDs),
		exec:         e,
		availability: opts.Availability,
	}
}

// Repository exposes the underlying repository, for callers that need paths.
func (s *Service) Repository() *Repository { return s.repo }

// Initialized reports whether this project has an organization.
func (s *Service) Initialized() (bool, error) { return s.repo.Initialized() }

// Load returns the current organization.
func (s *Service) Load() (Snapshot, error) { return s.repo.Load() }

// runtime loads the project runtime once per service, since hiring, memory and
// context updates all need it.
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

// Availability reports which providers this machine can drive, detecting once.
func (s *Service) Available(ctx context.Context) Availability {
	if s.availability == nil {
		s.availability = DetectAvailability(ctx, s.exec)
	}
	return s.availability
}

// HireOptions describes a position to fill.
type HireOptions struct {
	Role             string
	Name             string
	Slug             string
	Provider         string
	Department       string
	ReportsTo        string
	Mission          string
	Capabilities     []string
	Responsibilities []string
	AllowUnavailable bool
	Inactive         bool
}

// HireResult reports a completed hire.
type HireResult struct {
	Agent    agent.Agent  `json:"agent"`
	Manager  *agent.Agent `json:"manager,omitempty"`
	File     string       `json:"file"`
	Warnings []string     `json:"warnings"`
}

// Hire adds an AI engineer to the organization.
//
// Every check runs before anything is written, and the agent file is written
// before the organization metadata: a hire that fails leaves no trace, and a
// hire that succeeds is never half-recorded.
func (s *Service) Hire(ctx context.Context, opts HireOptions) (HireResult, error) {
	snapshot, err := s.Load()
	if err != nil {
		return HireResult{}, err
	}
	rt, err := s.runtime()
	if err != nil {
		return HireResult{}, err
	}

	position, err := snapshot.Roles.Get(strings.TrimSpace(opts.Role))
	if err != nil {
		return HireResult{}, err
	}

	result := HireResult{Warnings: []string{}}
	roster := snapshot.Roster()

	// Capacity is checked before anything else that could mislead: there is no
	// point negotiating a provider for a position that cannot exist.
	if roster.ActiveCount() >= snapshot.Organization.Policies.MaxActiveAgents && !opts.Inactive {
		return HireResult{}, fmt.Errorf("%w: %d of %d active agents; raise max_active_agents or retire someone",
			ErrCapacityReached, roster.ActiveCount(), snapshot.Organization.Policies.MaxActiveAgents)
	}

	departmentSlug := strings.TrimSpace(opts.Department)
	if departmentSlug == "" {
		departmentSlug = position.Department
	}
	if _, ok := snapshot.Departments.BySlug(departmentSlug); !ok {
		return HireResult{}, fmt.Errorf("%w: %q (available: %s)",
			department.ErrNotFound, departmentSlug, strings.Join(snapshot.Departments.Slugs(), ", "))
	}

	selection, err := s.selectProvider(ctx, opts, position, snapshot)
	if err != nil {
		return HireResult{}, err
	}
	if selection.Warning != "" {
		result.Warnings = append(result.Warnings, selection.Warning)
	}

	name := strings.TrimSpace(opts.Name)
	if name == "" {
		name = position.Name
	}
	slug := strings.TrimSpace(opts.Slug)
	if slug == "" {
		slug = agent.Slugify(name)
	}
	if !agent.ValidSlug(slug) {
		return HireResult{}, fmt.Errorf("%w: slug %q may contain only lowercase letters, digits and hyphens",
			agent.ErrInvalidAgent, slug)
	}
	if roster.SlugTaken(slug, "") {
		return HireResult{}, fmt.Errorf("%w: %q is already used by an employed agent; pass --slug", ErrDuplicateSlug, slug)
	}

	hire := agent.New(s.ids.NewID(id.PrefixAgent), slug, name, position.Key, departmentSlug, selection.Provider, s.clock.Now())
	hire.Mission = strings.TrimSpace(opts.Mission)
	if hire.Mission == "" {
		hire.Mission = position.Description
	}
	hire.Responsibilities = agent.Merge(position.Responsibilities, opts.Responsibilities)
	hire.Capabilities = agent.Merge(position.Capabilities, opts.Capabilities)
	hire.WorkingRules = agent.WorkingRules{
		RequireTests:           snapshot.Organization.Policies.RequireTests,
		RequireReview:          snapshot.Organization.Policies.RequireReview,
		AllowDirectMainChanges: false,
	}

	switch {
	case opts.Inactive:
		hire.Status = agent.StatusInactive
	case !selection.Available:
		// An agent whose provider is missing is on the roster but cannot work.
		hire.Status = agent.StatusInactive
	}

	if reference := strings.TrimSpace(opts.ReportsTo); reference != "" {
		manager, err := s.resolveManager(snapshot, position, hire.ID, reference)
		if err != nil {
			return HireResult{}, err
		}
		hire.ReportsTo = manager.ID
		hire.ManagerRole = manager.Role
		result.Manager = &manager
	}

	if err := agent.Validate(hire); err != nil {
		return HireResult{}, err
	}

	// Validate the organization as it would be, before writing any of it.
	if err := s.validateProspective(snapshot, hire); err != nil {
		return HireResult{}, err
	}

	if err := s.repo.SaveAgent(hire); err != nil {
		return HireResult{}, err
	}
	if err := s.touch(snapshot.Organization); err != nil {
		return HireResult{}, err
	}

	// Leadership follows the org chart: the first active CTO becomes the
	// recorded technology leader.
	if position.Key == role.KeyCTO && snapshot.Organization.Leadership.CTOAgentID == "" && hire.Status == agent.StatusActive {
		updated := snapshot.Organization
		updated.Leadership.CTOAgentID = hire.ID
		updated.Organization.UpdatedAt = s.clock.Now().UTC()
		if err := s.repo.SaveOrganization(updated); err != nil {
			return HireResult{}, err
		}
	}

	result.Agent = hire
	result.File = s.repo.AgentFile(hire)

	s.remember(rt, &result.Warnings, memory.Fact, memory.Input{
		Title:   fmt.Sprintf("%s assigned to %s", hire.Name, hire.Provider.Display()),
		Content: fmt.Sprintf("%s was hired as %s in %s, driven by %s.", hire.Name, position.Name, snapshot.Departments.Name(hire.Department), hire.Provider.Display()),
		Tags:    []string{"organization", "hire", string(hire.Provider)},
		Source:  memory.SourceAgent,
	})
	if result.Manager != nil {
		s.remember(rt, &result.Warnings, memory.Decision, memory.Input{
			Title:   fmt.Sprintf("%s reports to %s", hire.Name, result.Manager.Name),
			Content: fmt.Sprintf("%s (%s) was placed under %s (%s) in the reporting hierarchy.", hire.Name, hire.Role, result.Manager.Name, result.Manager.Role),
			Tags:    []string{"organization", "hierarchy"},
			Source:  memory.SourceAgent,
		})
	}
	s.updateContext(rt, &result.Warnings)

	return result, nil
}

// selectProvider resolves the provider for a hire.
func (s *Service) selectProvider(ctx context.Context, opts HireOptions, position role.Role, snapshot Snapshot) (Selection, error) {
	requested := agent.Provider(strings.TrimSpace(opts.Provider))
	if requested != "" {
		parsed, err := agent.ParseProvider(string(requested))
		if err != nil {
			return Selection{}, err
		}
		requested = parsed
	}
	return SelectProvider(requested, position.RecommendedProvider,
		snapshot.Organization.Policies.DefaultProvider, s.Available(ctx), opts.AllowUnavailable)
}

// resolveManager validates a proposed reporting relationship: the manager must
// exist, be active, be allowed to manage this role, and not create a cycle.
func (s *Service) resolveManager(snapshot Snapshot, position role.Role, agentID, reference string) (agent.Agent, error) {
	roster := snapshot.Roster()

	manager, ok := roster.Find(reference)
	if !ok {
		return agent.Agent{}, fmt.Errorf("%w: no agent %q to report to", ErrAgentNotFound, reference)
	}
	if _, err := roster.CheckManager(agentID, manager.ID); err != nil {
		return agent.Agent{}, err
	}

	managerRole, ok := snapshot.Roles.Find(manager.Role)
	if !ok {
		return agent.Agent{}, fmt.Errorf("%w: manager %s holds unknown role %q", ErrInvalidOrganization, manager.ID, manager.Role)
	}
	if !managerRole.ManagesAgents {
		return agent.Agent{}, fmt.Errorf("%w: %s is a %s and does not manage agents",
			ErrManagerNotAllowed, manager.Name, managerRole.Name)
	}
	if !position.AllowsManager(manager.Role) {
		allowed := "the founder only"
		if len(position.AllowedManagers) > 0 {
			allowed = strings.Join(position.AllowedManagers, ", ")
		}
		return agent.Agent{}, fmt.Errorf("%w: a %s may report to %s, not to a %s",
			ErrManagerNotAllowed, position.Key, allowed, manager.Role)
	}
	return manager, nil
}

// touch records that the organization changed.
func (s *Service) touch(file File) error {
	file.Organization.UpdatedAt = s.clock.Now().UTC()
	return s.repo.SaveOrganization(file)
}

// remember writes a durable memory entry. A memory failure is reported as a
// warning: the organization change already succeeded, and losing the note is
// not worth failing the command over.
func (s *Service) remember(rt *runtime.Runtime, warnings *[]string, category memory.Category, input memory.Input) {
	if rt == nil || rt.Memory == nil {
		return
	}
	if _, err := rt.Memory.Add(category, input); err != nil && warnings != nil {
		*warnings = append(*warnings, "memory entry not recorded: "+err.Error())
	}
}
