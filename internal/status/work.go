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
	Initialized  bool   `json:"initialized"`
	Healthy      bool   `json:"healthy"`
	ActiveGoals  int    `json:"active_goals"`
	TotalTasks   int    `json:"total_tasks"`
	Ready        int    `json:"ready"`
	InProgress   int    `json:"in_progress"`
	Blocked      int    `json:"blocked"`
	InReview     int    `json:"in_review"`
	Completed    int    `json:"completed"`
	LatestPlanID string `json:"latest_plan_id,omitempty"`
	PlanStatus   string `json:"plan_status,omitempty"`
	Detail       string `json:"detail,omitempty"`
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
		case task.StatusReady:
			work.Ready++
		case task.StatusInProgress, task.StatusAssigned:
			work.InProgress++
		case task.StatusBlocked:
			work.Blocked++
		case task.StatusInReview:
			work.InReview++
		case task.StatusCompleted:
			work.Completed++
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
