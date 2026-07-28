package task

import (
	"fmt"
	"sort"
)

// Filter narrows a listing.
type Filter struct {
	Goal       string
	Status     string
	Type       string
	Priority   string
	Department string
	Assignee   string
	Unassigned bool
	Blocked    bool
	Ready      bool
	Label      string
}

// List returns the tasks matching a filter, in deterministic display order.
func (s *Service) List(filter Filter) ([]Task, error) {
	if _, err := s.repo.Ensure(); err != nil {
		return nil, err
	}
	tasks, err := s.repo.LoadAll()
	if err != nil {
		return nil, err
	}

	matches := make([]Task, 0, len(tasks))
	for _, t := range tasks {
		switch {
		case filter.Goal != "" && t.GoalID != filter.Goal:
		case filter.Status != "" && string(t.Status) != filter.Status:
		case filter.Type != "" && string(t.Type) != filter.Type:
		case filter.Priority != "" && string(t.Priority) != filter.Priority:
		case filter.Department != "" && t.Department != filter.Department:
		case filter.Assignee != "" && !t.HasAssignee(filter.Assignee):
		case filter.Unassigned && len(t.Assignment.AgentIDs) > 0:
		case filter.Blocked && t.Status != StatusBlocked:
		case filter.Ready && !s.isReady(t, tasks):
		case filter.Label != "" && !hasLabel(t.Labels, filter.Label):
		default:
			matches = append(matches, t)
		}
	}
	Sort(matches)
	return matches, nil
}

// isReady reports whether a task is available to start right now: it is
// specifically in the "ready" status (not yet assigned, not yet in
// progress) and every required dependency is satisfied. "assigned" tasks are
// deliberately excluded — --status assigned already finds those.
func (s *Service) isReady(t Task, tasks []Task) bool {
	if t.Status != StatusReady {
		return false
	}
	ready, _ := Readiness(t, tasks)
	return ready
}

// ShowResult is one task with its readiness computed against the store.
type ShowResult struct {
	Task    Task     `json:"task"`
	Ready   bool     `json:"ready"`
	Reasons []string `json:"blocked_reasons,omitempty"`
}

// Show resolves a task by ID or slug, with dependencies/blocks resolved and
// a readiness summary attached.
func (s *Service) Show(reference string) (ShowResult, error) {
	if _, err := s.repo.Ensure(); err != nil {
		return ShowResult{}, err
	}
	tasks, err := s.repo.LoadAll()
	if err != nil {
		return ShowResult{}, err
	}
	for _, t := range tasks {
		if t.ID == reference || t.Slug == reference {
			ready, reasons := Readiness(t, tasks)
			// Readiness alone only checks dependencies; it says nothing
			// about the task's own current status. A task that is already
			// in_progress, blocked, in review, completed, cancelled, or
			// archived is not "ready to start" no matter how satisfied its
			// dependencies are — only Ready and Assigned tasks can actually
			// be started (task.Service.Start accepts exactly those two).
			if t.Status != StatusReady && t.Status != StatusAssigned {
				ready = false
				reasons = append([]string{fmt.Sprintf("task is %s; only ready or assigned tasks can start", t.Status)}, reasons...)
			}
			return ShowResult{Task: t, Ready: ready, Reasons: reasons}, nil
		}
	}
	return ShowResult{}, ErrNotFound
}

func hasLabel(labels []string, want string) bool {
	for _, l := range labels {
		if l == want {
			return true
		}
	}
	return false
}

func statusRank(status Status) int {
	switch status {
	case StatusBlocked:
		return 0
	case StatusInProgress:
		return 1
	case StatusInReview:
		return 2
	case StatusAssigned:
		return 3
	case StatusReady:
		return 4
	case StatusDraft:
		return 5
	case StatusCompleted:
		return 6
	case StatusCancelled:
		return 7
	case StatusArchived:
		return 8
	default:
		return 9
	}
}

func priorityRank(p Priority) int {
	switch p {
	case PriorityCritical:
		return 0
	case PriorityHigh:
		return 1
	case PriorityMedium:
		return 2
	case PriorityLow:
		return 3
	default:
		return 4
	}
}

// Sort orders tasks deterministically for display: status, priority,
// dependency depth (fewer requirements first), creation time, then title.
func Sort(tasks []Task) {
	sort.SliceStable(tasks, func(i, j int) bool {
		a, b := tasks[i], tasks[j]
		if statusRank(a.Status) != statusRank(b.Status) {
			return statusRank(a.Status) < statusRank(b.Status)
		}
		if priorityRank(a.Priority) != priorityRank(b.Priority) {
			return priorityRank(a.Priority) < priorityRank(b.Priority)
		}
		if len(a.Dependencies.Requires) != len(b.Dependencies.Requires) {
			return len(a.Dependencies.Requires) < len(b.Dependencies.Requires)
		}
		if !a.CreatedAt.Equal(b.CreatedAt) {
			return a.CreatedAt.Before(b.CreatedAt)
		}
		if a.Title != b.Title {
			return a.Title < b.Title
		}
		return a.ID < b.ID
	})
}

// CountUnfinished counts a goal's tasks that are neither completed nor
// cancelled — the check goal.Close uses before achieving a goal.
func (s *Service) CountUnfinished(goalID string) (int, error) {
	tasks, err := s.repo.ByGoal(goalID)
	if err != nil {
		return 0, err
	}
	var n int
	for _, t := range tasks {
		if t.Status != StatusCompleted && t.Status != StatusCancelled && t.Status != StatusArchived {
			n++
		}
	}
	return n, nil
}
