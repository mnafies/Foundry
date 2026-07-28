package status

import (
	"github.com/mnafies/foundry/internal/goal"
	"github.com/mnafies/foundry/internal/runtime"
	"github.com/mnafies/foundry/internal/task"
	"github.com/mnafies/foundry/internal/workplan"
)

// Work summarises the project's goals, tasks and latest execution plan.
//
// Like the organization and ORCH sections, this is an optional runtime
// extension: a project with no goals or tasks yet is reported as such, which
// is a state, not a fault. A corrupt work store is a fault, and says so.
type Work struct {
	Initialized bool `json:"initialized"`
	Healthy     bool `json:"healthy"`
	ActiveGoals int  `json:"active_goals"`
	TotalTasks  int  `json:"total_tasks"`

	// Task counts are kept in exact, mutually exclusive categories that
	// mirror task.Status: a task is in exactly one of these buckets, never
	// double-counted and never folded into a neighbouring one. In
	// particular, "assigned" (has an agent, not yet started) and
	// "in_progress" (actually being worked) are reported separately —
	// conflating them previously made every merely-assigned task look like
	// active work in flight, which it is not.
	Draft      int `json:"draft"`
	Ready      int `json:"ready"`
	Assigned   int `json:"assigned"`
	InProgress int `json:"in_progress"`
	Blocked    int `json:"blocked"`
	InReview   int `json:"in_review"`
	Completed  int `json:"completed"`
	Cancelled  int `json:"cancelled"`
	Archived   int `json:"archived"`

	LatestPlanID string `json:"latest_plan_id,omitempty"`
	PlanStatus   string `json:"plan_status,omitempty"`
	Detail       string `json:"detail,omitempty"`
}

// ActiveCount is the legacy aggregate "work in flight" figure state.yaml's
// Progress.ActiveTasks expects: every status that represents live,
// unfinished work, regardless of exactly which stage it is at. It exists
// only for that one backward-compatible summary field — the Work section
// itself always reports the exact categories above, never this rollup.
func (w Work) ActiveCount() int {
	return w.Ready + w.Assigned + w.InProgress + w.Blocked + w.InReview
}

// describeWork summarises goals and tasks for status.
func describeWork(rt *runtime.Runtime) Work {
	if rt == nil {
		return Work{}
	}

	goalService := goal.NewService(rt.Layout.Root, goal.Options{})
	initialized, err := goalService.Initialized()
	if err != nil {
		return Work{Detail: err.Error()}
	}
	if !initialized {
		return Work{}
	}

	goals, err := goalService.List(goal.Filter{})
	if err != nil {
		return Work{Initialized: true, Detail: err.Error()}
	}
	taskService := task.NewService(rt.Layout.Root, task.Options{})
	tasks, err := taskService.List(task.Filter{})
	if err != nil {
		return Work{Initialized: true, Detail: err.Error()}
	}

	work := Work{Initialized: true, Healthy: true}
	for _, g := range goals {
		if g.Status == goal.StatusActive {
			work.ActiveGoals++
		}
	}
	work.TotalTasks = len(tasks)
	for _, t := range tasks {
		switch t.Status {
		case task.StatusDraft:
			work.Draft++
		case task.StatusReady:
			work.Ready++
		case task.StatusAssigned:
			work.Assigned++
		case task.StatusInProgress:
			work.InProgress++
		case task.StatusBlocked:
			work.Blocked++
		case task.StatusInReview:
			work.InReview++
		case task.StatusCompleted:
			work.Completed++
		case task.StatusCancelled:
			work.Cancelled++
		case task.StatusArchived:
			work.Archived++
		}
	}

	planService := workplan.NewService(rt.Layout.Root, workplan.Options{})
	if plans, err := planService.List(workplan.Filter{}); err == nil && len(plans) > 0 {
		latest := plans[0]
		for _, p := range plans[1:] {
			if p.CreatedAt.After(latest.CreatedAt) {
				latest = p
			}
		}
		work.LatestPlanID = latest.ID
		work.PlanStatus = string(latest.Status)
	}

	return work
}

// workIssues reports work management that exists but cannot be read. Absence
// is never an issue: goals and tasks are optional.
func workIssues(w Work) []string {
	if w.Initialized && !w.Healthy {
		detail := w.Detail
		if detail == "" {
			detail = "work management is invalid"
		}
		return []string{"work: " + detail}
	}
	return nil
}
