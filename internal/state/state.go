// Package state models .foundry/state.yaml — where a project currently stands.
//
// The model is deliberately open to growth: later prompts add tasks, runs and
// org data, and they extend these structs rather than replacing them.
package state

import (
	"errors"
	"fmt"
	"time"

	"github.com/mnafies/foundry/internal/schema"
)

// ErrInvalidState reports state.yaml that cannot be trusted.
var ErrInvalidState = errors.New("invalid project state")

// Lifecycle is the coarse status of a project.
type Lifecycle string

// Known lifecycles.
const (
	LifecycleActive   Lifecycle = "active"
	LifecyclePaused   Lifecycle = "paused"
	LifecycleArchived Lifecycle = "archived"
)

// Phase is where the project sits in its build-out.
type Phase string

// Known phases.
const (
	// PhaseInception is where a freshly generated project starts: the shape
	// exists, the product does not yet.
	PhaseInception  Phase = "inception"
	PhaseFoundation Phase = "foundation"
	PhaseBuild      Phase = "build"
	PhaseHardening  Phase = "hardening"
	PhaseRelease    Phase = "release"
)

// RunStatus describes the outcome of the most recent orchestrated run.
type RunStatus string

// Known run statuses.
const (
	RunNever     RunStatus = "never"
	RunRunning   RunStatus = "running"
	RunSucceeded RunStatus = "succeeded"
	RunFailed    RunStatus = "failed"
)

// State is the full contents of state.yaml.
type State struct {
	Version          int       `yaml:"version" json:"version"`
	Lifecycle        Lifecycle `yaml:"lifecycle" json:"lifecycle"`
	Phase            Phase     `yaml:"phase" json:"phase"`
	CurrentGoal      string    `yaml:"current_goal" json:"current_goal"`
	CurrentMilestone string    `yaml:"current_milestone" json:"current_milestone"`
	CurrentSprint    int       `yaml:"current_sprint" json:"current_sprint"`
	Progress         Progress  `yaml:"progress" json:"progress"`
	LastRun          LastRun   `yaml:"last_run" json:"last_run"`
	UpdatedAt        time.Time `yaml:"updated_at" json:"updated_at"`
}

// Progress counts the work tracked for the project.
type Progress struct {
	CompletedTasks int `yaml:"completed_tasks" json:"completed_tasks"`
	ActiveTasks    int `yaml:"active_tasks" json:"active_tasks"`
	BlockedTasks   int `yaml:"blocked_tasks" json:"blocked_tasks"`
	TotalTasks     int `yaml:"total_tasks" json:"total_tasks"`
}

// LastRun records the most recent orchestrated run.
type LastRun struct {
	ID          string     `yaml:"id" json:"id"`
	Status      RunStatus  `yaml:"status" json:"status"`
	StartedAt   *time.Time `yaml:"started_at" json:"started_at"`
	CompletedAt *time.Time `yaml:"completed_at" json:"completed_at"`
}

// Default is the state written for a newly initialized project.
func Default(now time.Time) State {
	return State{
		Version:          schema.Version,
		Lifecycle:        LifecycleActive,
		Phase:            PhaseFoundation,
		CurrentGoal:      "Build the Foundry project runtime",
		CurrentMilestone: "v0.1",
		CurrentSprint:    1,
		Progress:         Progress{},
		LastRun:          LastRun{Status: RunNever},
		UpdatedAt:        now.UTC(),
	}
}

// Validate checks state read from disk.
func Validate(s State) error {
	if err := schema.Check("project state", s.Version); err != nil {
		return err
	}
	if !validLifecycle(s.Lifecycle) {
		return fmt.Errorf("%w: unknown lifecycle %q", ErrInvalidState, s.Lifecycle)
	}
	if s.Phase == "" {
		return fmt.Errorf("%w: missing phase", ErrInvalidState)
	}
	if s.CurrentSprint < 0 {
		return fmt.Errorf("%w: current_sprint is negative (%d)", ErrInvalidState, s.CurrentSprint)
	}
	if err := validateProgress(s.Progress); err != nil {
		return err
	}
	if !validRunStatus(s.LastRun.Status) {
		return fmt.Errorf("%w: unknown last run status %q", ErrInvalidState, s.LastRun.Status)
	}
	if s.UpdatedAt.IsZero() {
		return fmt.Errorf("%w: missing updated_at", ErrInvalidState)
	}
	return nil
}

func validateProgress(p Progress) error {
	counts := map[string]int{
		"completed_tasks": p.CompletedTasks,
		"active_tasks":    p.ActiveTasks,
		"blocked_tasks":   p.BlockedTasks,
		"total_tasks":     p.TotalTasks,
	}
	for _, name := range []string{"completed_tasks", "active_tasks", "blocked_tasks", "total_tasks"} {
		if counts[name] < 0 {
			return fmt.Errorf("%w: %s is negative (%d)", ErrInvalidState, name, counts[name])
		}
	}
	if sum := p.CompletedTasks + p.ActiveTasks + p.BlockedTasks; sum > p.TotalTasks {
		return fmt.Errorf("%w: task counts (%d) exceed total_tasks (%d)", ErrInvalidState, sum, p.TotalTasks)
	}
	return nil
}

func validLifecycle(l Lifecycle) bool {
	switch l {
	case LifecycleActive, LifecyclePaused, LifecycleArchived:
		return true
	default:
		return false
	}
}

func validRunStatus(s RunStatus) bool {
	switch s {
	case RunNever, RunRunning, RunSucceeded, RunFailed:
		return true
	default:
		return false
	}
}
