package state

import (
	"errors"
	"testing"
	"time"
)

var now = time.Date(2026, 7, 1, 10, 0, 0, 0, time.UTC)

func TestDefaultStateIsValid(t *testing.T) {
	got := Default(now)

	if err := Validate(got); err != nil {
		t.Fatalf("Validate(Default()) = %v, want nil", err)
	}
	if got.Lifecycle != LifecycleActive || got.Phase != PhaseFoundation {
		t.Errorf("default = %+v, want an active project in the foundation phase", got)
	}
	if got.LastRun.Status != RunNever {
		t.Errorf("last run status = %q, want %q", got.LastRun.Status, RunNever)
	}
	if !got.UpdatedAt.Equal(now) {
		t.Errorf("UpdatedAt = %v, want the injected time %v", got.UpdatedAt, now)
	}
}

func TestValidateRejectsNegativeCounts(t *testing.T) {
	fields := map[string]func(*State){
		"completed": func(s *State) { s.Progress.CompletedTasks = -1 },
		"active":    func(s *State) { s.Progress.ActiveTasks = -2 },
		"blocked":   func(s *State) { s.Progress.BlockedTasks = -3 },
		"total":     func(s *State) { s.Progress.TotalTasks = -4 },
		"sprint":    func(s *State) { s.CurrentSprint = -1 },
	}

	for name, mutate := range fields {
		t.Run(name, func(t *testing.T) {
			s := Default(now)
			mutate(&s)

			if err := Validate(s); !errors.Is(err, ErrInvalidState) {
				t.Errorf("Validate() = %v, want ErrInvalidState", err)
			}
		})
	}
}

func TestValidateRejectsInconsistentTotals(t *testing.T) {
	s := Default(now)
	s.Progress = Progress{CompletedTasks: 3, ActiveTasks: 2, BlockedTasks: 1, TotalTasks: 4}

	if err := Validate(s); !errors.Is(err, ErrInvalidState) {
		t.Errorf("Validate() = %v, want ErrInvalidState for counts exceeding the total", err)
	}
}

func TestValidateRejectsUnknownEnums(t *testing.T) {
	tests := map[string]func(*State){
		"lifecycle":  func(s *State) { s.Lifecycle = "retired" },
		"run status": func(s *State) { s.LastRun.Status = "exploded" },
		"phase":      func(s *State) { s.Phase = "" },
	}

	for name, mutate := range tests {
		t.Run(name, func(t *testing.T) {
			s := Default(now)
			mutate(&s)

			if err := Validate(s); err == nil {
				t.Error("Validate() = nil, want an error")
			}
		})
	}
}

func TestValidateRejectsUnsupportedSchemaVersion(t *testing.T) {
	s := Default(now)
	s.Version = 99

	if err := Validate(s); err == nil {
		t.Error("Validate() = nil, want an unsupported schema error")
	}
}

func TestValidateRequiresATimestamp(t *testing.T) {
	s := Default(now)
	s.UpdatedAt = time.Time{}

	if err := Validate(s); !errors.Is(err, ErrInvalidState) {
		t.Errorf("Validate() = %v, want ErrInvalidState", err)
	}
}
