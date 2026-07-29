package run

import (
	"os"
	"strings"

	"github.com/mnafies/foundry/internal/clock"
	"github.com/mnafies/foundry/internal/exec"
	"github.com/mnafies/foundry/internal/goal"
	"github.com/mnafies/foundry/internal/id"
	"github.com/mnafies/foundry/internal/memory"
	"github.com/mnafies/foundry/internal/orchsync"
	"github.com/mnafies/foundry/internal/organization"
	"github.com/mnafies/foundry/internal/runner"
	"github.com/mnafies/foundry/internal/runtime"
	"github.com/mnafies/foundry/internal/task"
	"github.com/mnafies/foundry/internal/workplan"
)

// Options injects everything the service depends on, so run behaviour is
// deterministic in tests: no wall clock, no random identifiers, no real
// provider CLI, no real subprocess supervision unless a test wants exactly
// that.
type Options struct {
	Clock    clock.Clock
	IDs      id.Generator
	Exec     exec.Executor
	Runners  *runner.Registry
	Hostname string
}

// Service is the run application layer.
type Service struct {
	root  string
	repo  *Repository
	clock clock.Clock
	ids   id.Generator
	exec  exec.Executor

	runners  *runner.Registry
	hostname string

	tasks *task.Repository
	goals *goal.Repository
	plans *workplan.Repository

	loadedRT *runtime.Runtime
}

// NewService builds the service for a project root.
func NewService(root string, opts Options) *Service {
	e := opts.Exec
	if e == nil {
		e = exec.System()
	}
	runners := opts.Runners
	if runners == nil {
		runners = runner.Default(e)
	}
	hostname := opts.Hostname
	if hostname == "" {
		if h, err := os.Hostname(); err == nil {
			hostname = h
		} else {
			hostname = "unknown"
		}
	}

	return &Service{
		root:     root,
		repo:     NewRepository(root),
		clock:    clock.Or(opts.Clock),
		ids:      id.Or(opts.IDs),
		exec:     e,
		runners:  runners,
		hostname: hostname,
		tasks:    task.NewRepository(root),
		goals:    goal.NewRepository(root),
		plans:    workplan.NewRepository(root),
	}
}

// Repository exposes the underlying repository, for callers that need paths.
func (s *Service) Repository() *Repository { return s.repo }

// Initialized reports whether this project has a run store.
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

// organizationSnapshot loads the project's organization, when one exists.
func (s *Service) organizationSnapshot() (organization.Snapshot, bool, error) {
	svc := organization.NewService(s.root, organization.Options{Exec: s.exec})
	initialized, err := svc.Initialized()
	if err != nil || !initialized {
		return organization.Snapshot{}, false, err
	}
	snapshot, err := svc.Load()
	if err != nil {
		return organization.Snapshot{}, false, err
	}
	return snapshot, true, nil
}

// orchMappingFor resolves a Foundry agent's ORCH agent ID, when ORCH is
// integrated and mapped — read-only, and only ever used as metadata on the
// run record. Nothing here calls ORCH to create or run anything.
func (s *Service) orchMappingFor(agentID string) string {
	svc := orchsync.NewService(s.root, orchsync.Options{Exec: s.exec})
	if ok, _ := svc.Repository().Initialized(); !ok {
		return ""
	}
	mappings, err := svc.Repository().LoadMappings()
	if err != nil {
		return ""
	}
	if mapping, ok := mappings.AgentFor(agentID); ok {
		return mapping.OrchAgentID
	}
	return ""
}

// remember writes a durable memory entry. A memory failure is reported as a
// warning: the run change already succeeded, and losing the note is not
// worth failing the command over.
func (s *Service) remember(rt *runtime.Runtime, warnings *[]string, category memory.Category, input memory.Input) {
	if rt == nil || rt.Memory == nil {
		return
	}
	if _, err := rt.Memory.Add(category, input); err != nil && warnings != nil {
		*warnings = append(*warnings, "memory entry not recorded: "+err.Error())
	}
}

// rememberOnceForRun is remember, but skipped if an entry already exists
// with the same title whose content mentions this run — so a run resumed
// several times into the same outcome (the same interaction request, the
// same lack of changes) does not pile up near-identical facts every
// attempt. A genuinely new situation (different title, or first occurrence
// for this run) is still recorded.
func (s *Service) rememberOnceForRun(rt *runtime.Runtime, warnings *[]string, category memory.Category, runID string, input memory.Input) {
	if rt == nil || rt.Memory == nil {
		return
	}
	entries, err := rt.Memory.List(memory.Filter{Category: category})
	if err == nil {
		for _, entry := range entries {
			if entry.Title == input.Title && strings.Contains(entry.Content, runID) {
				return
			}
		}
	}
	s.remember(rt, warnings, category, input)
}
