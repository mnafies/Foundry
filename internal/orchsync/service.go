package orchsync

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/mnafies/foundry/internal/clock"
	"github.com/mnafies/foundry/internal/exec"
	"github.com/mnafies/foundry/internal/git"
	"github.com/mnafies/foundry/internal/id"
	"github.com/mnafies/foundry/internal/memory"
	"github.com/mnafies/foundry/internal/orch"
	"github.com/mnafies/foundry/internal/organization"
	"github.com/mnafies/foundry/internal/runtime"
	"github.com/mnafies/foundry/internal/storage"
)

// ID prefixes for the integration's own identifiers.
const (
	PrefixPlan = "plan_"
	PrefixSync = "sync_"
)

// Options injects everything the integration depends on, so synchronisation is
// deterministic in tests and never needs a real ORCH.
type Options struct {
	Clock   clock.Clock
	IDs     id.Generator
	Exec    exec.Executor
	Adapter orch.Adapter
}

// Service is the integration's application layer.
type Service struct {
	root    string
	repo    *Repository
	clock   clock.Clock
	ids     id.Generator
	exec    exec.Executor
	adapter orch.Adapter

	loadedRT  *runtime.Runtime
	inspected *orch.Capabilities
}

// NewService builds the integration service for a project root.
func NewService(root string, opts Options) *Service {
	e := opts.Exec
	if e == nil {
		e = exec.System()
	}
	adapter := opts.Adapter
	if adapter == nil {
		adapter = orch.NewCLI(e)
	}
	return &Service{
		root:    root,
		repo:    NewRepository(root),
		clock:   clock.Or(opts.Clock),
		ids:     id.Or(opts.IDs),
		exec:    e,
		adapter: adapter,
	}
}

// Repository exposes the integration's files.
func (s *Service) Repository() *Repository { return s.repo }

// Initialized reports whether this project has an ORCH integration.
func (s *Service) Initialized() (bool, error) { return s.repo.Initialized() }

// Capabilities inspects ORCH once per service.
func (s *Service) Capabilities(ctx context.Context) (orch.Capabilities, error) {
	if s.inspected != nil {
		return *s.inspected, nil
	}
	capabilities, err := s.adapter.Inspect(ctx, s.root)
	if err != nil {
		return capabilities, err
	}
	s.inspected = &capabilities
	return capabilities, nil
}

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

// organization loads and validates the project's organization, which is the
// authoritative input to everything this package does.
func (s *Service) organization(ctx context.Context, requireValid bool) (organization.Snapshot, error) {
	service := organization.NewService(s.root, organization.Options{
		Clock: s.clock, IDs: s.ids, Exec: s.exec,
	})

	snapshot, err := service.Load()
	if err != nil {
		return organization.Snapshot{}, err
	}
	if requireValid {
		if report := service.Validate(ctx); !report.Valid() {
			return organization.Snapshot{}, fmt.Errorf(
				"%w: the Foundry organization is invalid (%s); fix it with \"foundry org validate\" before synchronizing",
				organization.ErrValidationFailed, report.FirstFailure())
		}
	}
	return snapshot, nil
}

// InitOptions are the choices made when wiring ORCH into a project.
type InitOptions struct {
	Force             bool
	SkipOrchWorkspace bool
	AllowUnavailable  bool
}

// InitResult reports a completed initialization.
type InitResult struct {
	Config       Config            `json:"config"`
	State        State             `json:"state"`
	Capabilities orch.Capabilities `json:"capabilities"`
	Workspace    orch.InitResult   `json:"workspace"`
	Resources    []ResourceResult  `json:"resources"`
	BackupDir    string            `json:"backup_dir,omitempty"`
	Warnings     []string          `json:"warnings"`
}

// ResourceResult is what happened to one integration file.
type ResourceResult struct {
	Path   string `json:"path"`
	Action string `json:"action"`
	Backup string `json:"backup,omitempty"`
}

// Actions recorded by initialization.
const (
	ActionCreated   = "created"
	ActionPreserved = "preserved"
	ActionReplaced  = "replaced"
)

// Count reports how many resources ended in an action.
func (r InitResult) Count(action string) int {
	var n int
	for _, resource := range r.Resources {
		if resource.Action == action {
			n++
		}
	}
	return n
}

// Init wires ORCH into a project.
//
// It requires a runtime and a valid organization — there is nothing to
// synchronise without them — and never destroys an existing ORCH workspace.
func (s *Service) Init(ctx context.Context, opts InitOptions) (InitResult, error) {
	rt, err := s.runtime()
	if err != nil {
		return InitResult{}, err
	}
	snapshot, err := s.organization(ctx, true)
	if err != nil {
		return InitResult{}, err
	}

	result := InitResult{Warnings: []string{}}
	now := s.clock.Now().UTC()

	capabilities, inspectErr := s.Capabilities(ctx)
	switch {
	case inspectErr != nil && !opts.AllowUnavailable:
		return InitResult{}, fmt.Errorf("%w; pass --allow-unavailable to record a degraded integration", inspectErr)
	case inspectErr != nil:
		result.Warnings = append(result.Warnings,
			"ORCH is unavailable: "+inspectErr.Error()+"; the integration is degraded and cannot synchronize")
	}
	result.Capabilities = capabilities

	if err := s.repo.EnsureDirs(); err != nil {
		return InitResult{}, err
	}

	config := DefaultConfig()
	state := NewState(now)
	state.OrchVersion = capabilities.Version
	state.Synchronized.OrganizationID = snapshot.Organization.Organization.ID

	switch {
	case inspectErr != nil || !capabilities.Available:
		state.Status = StatusDegraded
	case capabilities.Ready():
		state.Status = StatusReady
	default:
		state.Status = StatusInitialized
	}

	writer := &initWriter{repo: s.repo, force: opts.Force,
		backupDir: filepath.Join(BackupsDir, now.Format("20060102T150405Z")), result: &result}

	if err := writer.ensure(ConfigFile, func(path string) error { return storage.WriteYAML(path, config) }); err != nil {
		return InitResult{}, err
	}
	if err := writer.ensure(MappingsFile, func(path string) error {
		return storage.WriteYAML(path, NewMappings(snapshot.Organization.Organization.ID))
	}); err != nil {
		return InitResult{}, err
	}
	for _, keep := range []string{filepath.Join(SnapshotsDir, ".gitkeep"), filepath.Join(LocksDir, ".gitkeep")} {
		if err := writer.ensure(keep, func(path string) error { return storage.WriteText(path, "") }); err != nil {
			return InitResult{}, err
		}
	}

	// The ORCH workspace is prepared only when asked for and possible; an
	// existing one is left exactly as it is.
	if !opts.SkipOrchWorkspace && capabilities.Available {
		workspace, err := s.adapter.Initialize(ctx, s.root, orch.InitSpec{})
		if err != nil {
			return InitResult{}, fmt.Errorf("preparing the ORCH workspace: %w", err)
		}
		result.Workspace = workspace
		if workspace.Initialized {
			state.Status = StatusReady
		}
	} else if opts.SkipOrchWorkspace {
		result.Workspace = orch.InitResult{Skipped: true, Detail: "--skip-orch-workspace"}
		result.Warnings = append(result.Warnings, "the ORCH workspace was not touched; run \"foundry orch init\" without --skip-orch-workspace before synchronizing")
	}

	// State is written last, so it always describes files that already exist.
	if err := writer.ensure(StateFile, func(path string) error { return storage.WriteYAML(path, state) }); err != nil {
		return InitResult{}, err
	}

	result.Config = config
	result.State = state

	if result.Count(ActionCreated) > 0 {
		s.remember(rt, &result.Warnings, memory.Fact, memory.Input{
			Title:   "ORCH integration initialized" + versionSuffix(capabilities.Version),
			Content: fmt.Sprintf("Foundry drives ORCH as an execution backend for %s. The Foundry organization is authoritative; ORCH changes are reported as drift and never imported.", snapshot.Organization.Organization.Name),
			Tags:    []string{"orch", "integration"},
			Source:  memory.SourceAgent,
		})
		s.remember(rt, &result.Warnings, memory.Decision, memory.Input{
			Title:   "Foundry organization is authoritative over ORCH mappings",
			Content: "Synchronization runs one way, Foundry to ORCH. ORCH-side edits are surfaced by \"foundry orch diff\" and are never written back into .foundry.",
			Tags:    []string{"orch", "architecture"},
			Source:  memory.SourceAgent,
		})
	}
	return result, nil
}

func versionSuffix(version string) string {
	if version == "" {
		return ""
	}
	return " using ORCH " + version
}

// remember writes a durable memory entry, reporting failure as a warning: the
// integration change already happened.
func (s *Service) remember(rt *runtime.Runtime, warnings *[]string, category memory.Category, input memory.Input) {
	if rt == nil || rt.Memory == nil {
		return
	}
	if _, err := rt.Memory.Add(category, input); err != nil && warnings != nil {
		*warnings = append(*warnings, "memory entry not recorded: "+err.Error())
	}
}

// initWriter applies the create / preserve / replace policy, matching the
// runtime and organization initializers so an operator meets one behaviour.
type initWriter struct {
	repo      *Repository
	force     bool
	backupDir string
	result    *InitResult
}

func (w *initWriter) ensure(rel string, write func(path string) error) error {
	path := filepath.Join(w.repo.Layout().Dir, rel)

	exists, err := storage.Exists(path)
	if err != nil {
		return err
	}

	switch {
	case !exists:
		if err := write(path); err != nil {
			return err
		}
		w.record(rel, path, ActionCreated, "")
	case !w.force:
		w.record(rel, path, ActionPreserved, "")
	default:
		backup, err := w.backup(rel, path)
		if err != nil {
			return err
		}
		if err := write(path); err != nil {
			return err
		}
		w.record(rel, path, ActionReplaced, backup)
	}
	return nil
}

func (w *initWriter) backup(rel, path string) (string, error) {
	empty, err := storage.IsEmpty(path)
	if err != nil || empty {
		return "", err
	}

	dest := filepath.Join(w.repo.Layout().Dir, w.backupDir, rel)
	if err := storage.Copy(path, dest); err != nil {
		return "", fmt.Errorf("backing up %s: %w", rel, err)
	}
	w.result.BackupDir = w.repo.Layout().Rel(filepath.Join(w.repo.Layout().Dir, w.backupDir))
	return w.repo.Layout().Rel(dest), nil
}

func (w *initWriter) record(rel, path, action, backup string) {
	w.result.Resources = append(w.result.Resources, ResourceResult{
		Path: w.repo.Layout().Rel(path), Action: action, Backup: backup,
	})
}

// Plan compares the organization with ORCH and produces a reviewable proposal.
//
// It mutates nothing except the stored plan: planning must be safe to run at
// any time, including from CI.
func (s *Service) Plan(ctx context.Context, refresh bool) (Plan, error) {
	config, err := s.repo.LoadConfig()
	if err != nil {
		return Plan{}, err
	}
	snapshot, err := s.organization(ctx, config.Synchronization.RequireValidOrganization)
	if err != nil {
		return Plan{}, err
	}
	mappings, err := s.repo.LoadMappings()
	if err != nil {
		return Plan{}, err
	}

	capabilities, err := s.Capabilities(ctx)
	if err != nil {
		return Plan{}, err
	}

	remote, err := s.remoteState(ctx, capabilities)
	if err != nil {
		return Plan{}, err
	}

	desired := BuildDesired(snapshot, config)
	plan := BuildPlan(s.ids.NewID(PrefixPlan), s.clock.Now(), desired, mappings, remote, capabilities)

	if err := s.repo.SavePlan(plan); err != nil {
		return Plan{}, err
	}

	state, err := s.repo.LoadState()
	if err == nil {
		now := s.clock.Now().UTC()
		state.LastPlanID = plan.ID
		state.LastPlanAt = &now
		state.OrchVersion = capabilities.Version
		state.UpdatedAt = now
		if plan.HasConflicts() {
			state.Status = StatusConflict
		} else if plan.Summary.Create+plan.Summary.Update > 0 {
			state.Status = StatusOutOfSync
		}
		if err := s.repo.SaveState(state); err != nil {
			return Plan{}, err
		}
	}
	return plan, nil
}

// remoteState reads ORCH's current teams and agents, tolerating a workspace
// that does not exist yet: an empty backend is a legitimate starting point.
func (s *Service) remoteState(ctx context.Context, capabilities orch.Capabilities) (RemoteState, error) {
	if !capabilities.Available || !capabilities.WorkspaceInitialized {
		return NewRemoteState(nil, nil), nil
	}

	teams, err := s.adapter.ListTeams(ctx, s.root)
	if err != nil {
		return RemoteState{}, err
	}
	agents, err := s.adapter.ListAgents(ctx, s.root)
	if err != nil {
		return RemoteState{}, err
	}
	return NewRemoteState(teams, agents), nil
}

// gitClean reports whether the project's working tree is clean.
func (s *Service) gitClean(ctx context.Context) (bool, error) {
	inspector := git.NewInspector(s.exec, s.root)
	return inspector.Clean(ctx)
}

// hostname is recorded in the sync lock, for a human reading a stuck lock.
func hostname() string {
	name, err := os.Hostname()
	if err != nil {
		return "unknown"
	}
	return name
}

// touchState updates and persists the integration state.
func (s *Service) touchState(mutate func(*State)) error {
	state, err := s.repo.LoadState()
	if err != nil {
		return err
	}
	mutate(&state)
	state.UpdatedAt = s.clock.Now().UTC()
	return s.repo.SaveState(state)
}

// planAge is how long a stored plan stays usable. Beyond this a re-plan is
// required even when nothing changed, because the operator's picture of ORCH
// has gone cold.
const planAge = 24 * time.Hour
