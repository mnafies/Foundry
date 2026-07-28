package task

import (
	"fmt"
	"strings"
)

// AssignOptions describes an assignment request.
type AssignOptions struct {
	Agents   []string
	Replace  bool
	Reviewer string
}

// AssignResult reports a completed assignment.
type AssignResult struct {
	Task     Task     `json:"task"`
	Warnings []string `json:"warnings"`
}

// activeTaskCount counts how many active tasks an agent already carries,
// across the whole store.
func activeTaskCount(tasks []Task, agentID string) int {
	var n int
	for _, t := range tasks {
		if !t.Status.Active() {
			continue
		}
		if t.HasAssignee(agentID) {
			n++
		}
	}
	return n
}

// Assign adds one or more agents to a task.
func (s *Service) Assign(reference string, opts AssignOptions) (AssignResult, error) {
	cfg, err := s.repo.Ensure()
	if err != nil {
		return AssignResult{}, err
	}

	t, err := s.repo.Find(reference)
	if err != nil {
		return AssignResult{}, err
	}

	result := AssignResult{Warnings: []string{}}

	if opts.Replace {
		t.Assignment.AgentIDs = nil
	}

	tasks, err := s.repo.LoadAll()
	if err != nil {
		return AssignResult{}, err
	}

	for _, reference := range opts.Agents {
		reference = strings.TrimSpace(reference)
		if reference == "" {
			continue
		}
		candidate, err := s.resolveAgent(reference)
		if err != nil {
			return AssignResult{}, err
		}
		if t.HasAssignee(candidate.ID) {
			continue
		}
		if len(t.Assignment.AgentIDs) >= cfg.Limits.MaximumAssigneesPerTask {
			return AssignResult{}, fmt.Errorf("%w: maximum of %d assignees", ErrInvalidTask, cfg.Limits.MaximumAssigneesPerTask)
		}
		active := activeTaskCount(tasks, candidate.ID)
		if active >= cfg.Limits.MaximumActiveTasksPerAgent {
			return AssignResult{}, fmt.Errorf("%w: %q already has %d active tasks, the configured limit",
				ErrAgentOverCapacity, candidate.Name, active)
		}
		if t.Department != "" && candidate.Department != t.Department {
			result.Warnings = append(result.Warnings,
				fmt.Sprintf("%s is in %s, not %s", candidate.Name, candidate.Department, t.Department))
		}
		if recommended := RecommendedRole(t.Type); recommended != "" && candidate.Role != recommended {
			result.Warnings = append(result.Warnings,
				fmt.Sprintf("%s usually suits a %s task better than %s", recommended, t.Type, candidate.Role))
		}
		t.Assignment.AgentIDs = append(t.Assignment.AgentIDs, candidate.ID)
	}

	if reference := strings.TrimSpace(opts.Reviewer); reference != "" {
		reviewer, err := s.resolveAgent(reference)
		if err != nil {
			return AssignResult{}, fmt.Errorf("%w: %w", ErrReviewerRequired, err)
		}
		if warning := s.reviewerEligibilityWarning(reviewer); warning != "" {
			result.Warnings = append(result.Warnings, warning)
		}
		t.Review.ReviewerAgentID = reviewer.ID
		t.Review.Required = true
	}

	now := s.clock.Now().UTC()
	if len(t.Assignment.AgentIDs) > 0 {
		t.Assignment.AssignedAt = &now
		if t.Status == StatusReady {
			t.Status = StatusAssigned
		}
	}
	t.UpdatedAt = now

	if err := Validate(t); err != nil {
		return AssignResult{}, err
	}
	if err := s.repo.Save(t); err != nil {
		return AssignResult{}, err
	}
	result.Task = t
	return result, nil
}

// UnassignOptions describes an unassignment request.
type UnassignOptions struct {
	Agent string
	All   bool
	Force bool
}

// UnassignResult reports a completed unassignment.
type UnassignResult struct {
	Task     Task     `json:"task"`
	Warnings []string `json:"warnings"`
}

// Unassign removes one or every agent from a task.
func (s *Service) Unassign(reference string, opts UnassignOptions) (UnassignResult, error) {
	if _, err := s.repo.Ensure(); err != nil {
		return UnassignResult{}, err
	}
	t, err := s.repo.Find(reference)
	if err != nil {
		return UnassignResult{}, err
	}

	result := UnassignResult{Warnings: []string{}}

	if t.Status == StatusInProgress && !opts.Force {
		willEmpty := opts.All || (opts.Agent != "" && len(t.Assignment.AgentIDs) <= 1)
		if willEmpty {
			return UnassignResult{}, fmt.Errorf("%w: cannot remove the last assignee from an in-progress task; use --force",
				ErrAssigneeRequired)
		}
	}

	switch {
	case opts.All:
		t.Assignment.AgentIDs = nil
	case opts.Agent != "":
		candidate, err := s.resolveAgent(opts.Agent)
		agentID := opts.Agent
		if err == nil {
			agentID = candidate.ID
		}
		next := make([]string, 0, len(t.Assignment.AgentIDs))
		for _, id := range t.Assignment.AgentIDs {
			if id != agentID {
				next = append(next, id)
			}
		}
		t.Assignment.AgentIDs = next
	default:
		return UnassignResult{}, fmt.Errorf("%w: specify --agent or --all", ErrInvalidTask)
	}

	if len(t.Assignment.AgentIDs) == 0 {
		t.Assignment.AssignedAt = nil
		if t.Status == StatusAssigned {
			t.Status = StatusReady
		}
	}
	t.UpdatedAt = s.clock.Now().UTC()

	if err := Validate(t); err != nil {
		return UnassignResult{}, err
	}
	if err := s.repo.Save(t); err != nil {
		return UnassignResult{}, err
	}
	result.Task = t
	return result, nil
}
