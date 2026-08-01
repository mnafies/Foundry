package delivery

import (
	"os"
	"strings"

	"github.com/mnafies/foundry/internal/clock"
	"github.com/mnafies/foundry/internal/exec"
	"github.com/mnafies/foundry/internal/goal"
	"github.com/mnafies/foundry/internal/id"
	"github.com/mnafies/foundry/internal/memory"
	"github.com/mnafies/foundry/internal/organization"
	"github.com/mnafies/foundry/internal/run"
	"github.com/mnafies/foundry/internal/runtime"
	"github.com/mnafies/foundry/internal/task"
)

// Options injects everything the service depends on, so delivery behaviour
// is deterministic in tests: no wall clock, no random identifiers, no real
// Git process unless a test wants exactly that.
type Options struct {
	Clock    clock.Clock
	IDs      id.Generator
	Exec     exec.Executor
	Hostname string
}

// Service is the delivery application layer. It orchestrates existing
// domain services — internal/run, internal/task, internal/goal,
// internal/git — rather than owning their state: every field this package
// persists is coordination and audit, never a run's or task's own
// authoritative data.
type Service struct {
	root  string
	repo  *Repository
	clock clock.Clock
	ids   id.Generator
	exec  exec.Executor

	hostname string

	tasks *task.Service
	runs  *run.Service
	goals *goal.Service

	loadedRT *runtime.Runtime
}

// NewService builds the service for a project root.
func NewService(root string, opts Options) *Service {
	e := opts.Exec
	if e == nil {
		e = exec.System()
	}
	hostname := opts.Hostname
	if hostname == "" {
		if h, err := os.Hostname(); err == nil {
			hostname = h
		} else {
			hostname = "unknown"
		}
	}
	c := clock.Or(opts.Clock)
	g := id.Or(opts.IDs)

	return &Service{
		root:     root,
		repo:     NewRepository(root),
		clock:    c,
		ids:      g,
		exec:     e,
		hostname: hostname,
		tasks:    task.NewService(root, task.Options{Clock: c, IDs: g}),
		runs:     run.NewService(root, run.Options{Clock: c, IDs: g, Exec: e}),
		goals:    goal.NewService(root, goal.Options{Clock: c, IDs: g}),
	}
}

// Repository exposes the underlying repository, for callers that need
// paths.
func (s *Service) Repository() *Repository { return s.repo }

// Initialized reports whether this project has a delivery store.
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

// remember writes a durable memory entry. A memory failure is reported as a
// warning, never a command failure.
func (s *Service) remember(rt *runtime.Runtime, warnings *[]string, category memory.Category, input memory.Input) {
	if rt == nil || rt.Memory == nil {
		return
	}
	if _, err := rt.Memory.Add(category, input); err != nil && warnings != nil {
		*warnings = append(*warnings, "memory entry not recorded: "+err.Error())
	}
}

// rememberOnceForDelivery is remember, but skipped if an entry already
// exists with the same title whose content mentions this delivery — so a
// meaningful transition is recorded once, not on every idempotent repeat.
func (s *Service) rememberOnceForDelivery(rt *runtime.Runtime, warnings *[]string, category memory.Category, deliveryID string, input memory.Input) {
	if rt == nil || rt.Memory == nil {
		return
	}
	entries, err := rt.Memory.List(memory.Filter{Category: category})
	if err == nil {
		for _, entry := range entries {
			if entry.Title == input.Title && strings.Contains(entry.Content, deliveryID) {
				return
			}
		}
	}
	s.remember(rt, warnings, category, input)
}
