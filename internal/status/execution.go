package status

import (
	"github.com/mnafies/foundry/internal/run"
	"github.com/mnafies/foundry/internal/runtime"
)

// Execution summarises the project's controlled provider runs.
//
// Like organization, ORCH and work, this is an optional runtime extension: a
// project with no runs yet is reported as such, which is a state, not a
// fault. A corrupt run store is a fault, and degrades readiness rather than
// being silently ignored — but its mere absence never does.
type Execution struct {
	Initialized bool `json:"initialized"`
	Healthy     bool `json:"healthy"`

	Total     int `json:"total"`
	Prepared  int `json:"prepared"`
	Running   int `json:"running"`
	Succeeded int `json:"succeeded"`
	Failed    int `json:"failed"`

	// InterventionRequired and NoChanges count runs whose process exited
	// zero but whose work Outcome says the task is not actually done — a
	// provider waiting on a human, or a change-required task that produced
	// no change. Neither is counted in Succeeded.
	InterventionRequired int `json:"intervention_required"`
	NoChanges            int `json:"no_changes"`

	LatestRunID  string `json:"latest_run_id,omitempty"`
	LatestTask   string `json:"latest_task_id,omitempty"`
	LatestStatus string `json:"latest_status,omitempty"`

	Detail string `json:"detail,omitempty"`
}

// describeExecution summarises runs for status.
func describeExecution(rt *runtime.Runtime) Execution {
	if rt == nil {
		return Execution{}
	}

	service := run.NewService(rt.Layout.Root, run.Options{})
	initialized, err := service.Initialized()
	if err != nil {
		return Execution{Detail: err.Error()}
	}
	if !initialized {
		return Execution{}
	}

	runs, err := service.List(run.ListFilter{})
	if err != nil {
		// A run store that exists but cannot be read degrades readiness: it
		// is a fault, not an empty state.
		return Execution{Initialized: true, Detail: err.Error()}
	}

	exec := Execution{Initialized: true, Healthy: true, Total: len(runs)}
	for _, r := range runs {
		switch {
		case r.Status == run.StatusPrepared || r.Status == run.StatusApproved:
			exec.Prepared++
		case r.Status == run.StatusStarting || r.Status == run.StatusRunning || r.Status == run.StatusStopping:
			exec.Running++
		case r.Status == run.StatusSucceeded && r.Result.Outcome == run.OutcomeInterventionRequired:
			exec.InterventionRequired++
		case r.Status == run.StatusSucceeded && r.Result.Outcome == run.OutcomeNoChanges:
			exec.NoChanges++
		case r.Status == run.StatusSucceeded:
			// Runs written before Outcome existed have an empty Outcome and
			// are, by definition, counted as succeeded — reconciliation is
			// what corrects a genuinely false one.
			exec.Succeeded++
		case r.Status == run.StatusFailed || r.Status == run.StatusTimedOut:
			exec.Failed++
		}
	}
	if len(runs) > 0 {
		latest := runs[0]
		for _, r := range runs[1:] {
			if r.CreatedAt.After(latest.CreatedAt) {
				latest = r
			}
		}
		exec.LatestRunID = latest.ID
		exec.LatestTask = latest.TaskID
		exec.LatestStatus = string(latest.Status)
	}
	return exec
}

// executionIssues reports a run store that exists but cannot be read.
// Absence is never an issue: controlled execution is optional.
func executionIssues(e Execution) []string {
	if e.Initialized && !e.Healthy {
		detail := e.Detail
		if detail == "" {
			detail = "run store is invalid"
		}
		return []string{"run: " + detail}
	}
	return nil
}
