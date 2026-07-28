package resume

import (
	"fmt"
	"strings"

	"github.com/mnafies/foundry/internal/goal"
	"github.com/mnafies/foundry/internal/runtime"
	"github.com/mnafies/foundry/internal/task"
	"github.com/mnafies/foundry/internal/workplan"
)

// MaxActiveWorkItems caps how many in-flight tasks a briefing lists, so a
// large backlog does not flood the session with everything at once.
const MaxActiveWorkItems = 10

// GoalSummary is one goal in the briefing.
type GoalSummary struct {
	Title          string `json:"title"`
	Status         string `json:"status"`
	Priority       string `json:"priority"`
	CompletedTasks int    `json:"completed_tasks"`
	TotalTasks     int    `json:"total_tasks"`
}

// ActiveWorkItem is one task worth surfacing in a session's briefing.
type ActiveWorkItem struct {
	Title  string `json:"title"`
	Status string `json:"status"`
	Detail string `json:"detail,omitempty"`
}

// PlanSummary is the latest execution plan, for a briefing.
type PlanSummary struct {
	Name      string `json:"name"`
	Status    string `json:"status"`
	Waves     int    `json:"waves"`
	Conflicts int    `json:"conflicts"`
	Stale     bool   `json:"stale"`
}

// Work is the goals, active tasks and latest plan a session should know
// about.
type Work struct {
	Initialized bool             `json:"initialized"`
	Goals       []GoalSummary    `json:"goals,omitempty"`
	ActiveWork  []ActiveWorkItem `json:"active_work,omitempty"`
	Plan        *PlanSummary     `json:"plan,omitempty"`
}

// describeWork gathers the work-management briefing section. An absent work
// store degrades to Work{}, never an error: goals and tasks are optional.
func describeWork(rt *runtime.Runtime) Work {
	goalService := goal.NewService(rt.Layout.Root, goal.Options{})
	initialized, err := goalService.Initialized()
	if err != nil || !initialized {
		return Work{}
	}

	goals, err := goalService.List(goal.Filter{Status: string(goal.StatusActive)})
	if err != nil {
		return Work{Initialized: true}
	}
	taskService := task.NewService(rt.Layout.Root, task.Options{})
	allTasks, err := taskService.List(task.Filter{})
	if err != nil {
		return Work{Initialized: true}
	}

	work := Work{Initialized: true}
	for _, g := range goals {
		tasks, _ := taskService.Repository().ByGoal(g.ID)
		completed := 0
		for _, t := range tasks {
			if t.Status == task.StatusCompleted {
				completed++
			}
		}
		work.Goals = append(work.Goals, GoalSummary{
			Title: g.Title, Status: string(g.Status), Priority: string(g.Priority),
			CompletedTasks: completed, TotalTasks: len(tasks),
		})
	}

	for _, t := range allTasks {
		if len(work.ActiveWork) >= MaxActiveWorkItems {
			break
		}
		switch t.Status {
		case task.StatusInProgress, task.StatusAssigned, task.StatusBlocked, task.StatusInReview, task.StatusReady:
			detail := ""
			assignee := ""
			if len(t.Assignment.AgentIDs) > 0 {
				assignee = t.Assignment.AgentIDs[0]
			}
			switch t.Status {
			case task.StatusBlocked:
				detail = t.Blocker.Reason
			case task.StatusInProgress, task.StatusAssigned, task.StatusInReview:
				detail = assignee
			}
			work.ActiveWork = append(work.ActiveWork, ActiveWorkItem{
				Title: t.Title, Status: string(t.Status), Detail: detail,
			})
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
		stale, _ := planService.Stale(latest)
		work.Plan = &PlanSummary{
			Name: latest.Name, Status: string(latest.Status),
			Waves: len(latest.Waves), Conflicts: len(latest.Conflicts), Stale: stale,
		}
	}

	return work
}

// workMarkdown renders the Goals, Active Work and Execution Plan sections for
// the Markdown briefing.
func workMarkdown(w Work) string {
	if !w.Initialized {
		return ""
	}
	var out string
	if len(w.Goals) > 0 {
		out += "\n## Goals\n\n"
		for _, g := range w.Goals {
			out += fmt.Sprintf("### %s\n\n", g.Title)
			out += fmt.Sprintf("- Status: %s\n- Priority: %s\n- Progress: %d of %d tasks completed\n\n",
				g.Status, g.Priority, g.CompletedTasks, g.TotalTasks)
		}
	}
	if len(w.ActiveWork) > 0 {
		out += "\n## Active Work\n\n"
		for _, item := range w.ActiveWork {
			line := fmt.Sprintf("- %s — %s", item.Title, item.Status)
			if item.Detail != "" {
				line += " — " + item.Detail
			}
			out += line + "\n"
		}
	}
	if w.Plan != nil {
		out += "\n## Execution Plan\n\n"
		out += fmt.Sprintf("- Plan: %s\n- Status: %s\n- Waves: %d\n- Conflicts: %d\n- Stale: %s\n",
			w.Plan.Name, w.Plan.Status, w.Plan.Waves, w.Plan.Conflicts, yesNo(w.Plan.Stale))
	}
	return out
}

// writeWorkTerminal renders the Goals, Active Work and Execution Plan
// sections into the terminal briefing, using the same section() helper every
// other terminal section uses.
func writeWorkTerminal(out *strings.Builder, w Work) {
	if !w.Initialized {
		return
	}
	if len(w.Goals) > 0 {
		section(out, "Goals")
		for _, g := range w.Goals {
			fmt.Fprintf(out, "%s — %s, %s priority, %d/%d tasks completed\n",
				g.Title, g.Status, g.Priority, g.CompletedTasks, g.TotalTasks)
		}
	}
	if len(w.ActiveWork) > 0 {
		section(out, "Active Work")
		for _, item := range w.ActiveWork {
			line := fmt.Sprintf("%s — %s", item.Title, item.Status)
			if item.Detail != "" {
				line += " — " + item.Detail
			}
			fmt.Fprintln(out, line)
		}
	}
	if w.Plan != nil {
		section(out, "Execution Plan")
		fmt.Fprintf(out, "Plan: %s\nStatus: %s\nWaves: %d\nConflicts: %d\nStale: %s\n",
			w.Plan.Name, w.Plan.Status, w.Plan.Waves, w.Plan.Conflicts, yesNo(w.Plan.Stale))
	}
}
