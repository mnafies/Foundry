package task

import "fmt"

// Check is the verdict on one aspect of the task store.
type Check struct {
	Name   string `json:"name"`
	OK     bool   `json:"ok"`
	Detail string `json:"detail,omitempty"`
}

// ValidationReport is the outcome of inspecting the whole task store.
type ValidationReport struct {
	Checks []Check `json:"checks"`
}

// Valid reports whether every check passed.
func (r ValidationReport) Valid() bool {
	for _, check := range r.Checks {
		if !check.OK {
			return false
		}
	}
	return len(r.Checks) > 0
}

// Failures returns the checks that did not pass.
func (r ValidationReport) Failures() []Check {
	var failures []Check
	for _, check := range r.Checks {
		if !check.OK {
			failures = append(failures, check)
		}
	}
	return failures
}

// FirstFailure summarises the first problem.
func (r ValidationReport) FirstFailure() string {
	for _, check := range r.Checks {
		if !check.OK {
			return check.Name + ": " + check.Detail
		}
	}
	return ""
}

const (
	checkFiles       = "Task files"
	checkGoalRefs    = "Goal references"
	checkAssignments = "Agent assignments"
	checkDeps        = "Dependencies"
	checkAcceptance  = "Acceptance criteria"
	checkReview      = "Review policies"
	checkCapacity    = "Capacity limits"
	checkIndex       = "Indexes"
)

// Validate inspects every task file, its cross-references and the derived
// index.
func (s *Service) Validate() ValidationReport {
	var report ValidationReport

	initialized, err := s.repo.Initialized()
	if err != nil {
		report.fail(checkFiles, err.Error())
		return report
	}
	if !initialized {
		for _, name := range []string{checkFiles, checkGoalRefs, checkAssignments, checkDeps, checkAcceptance, checkReview, checkCapacity, checkIndex} {
			report.pass(name, "n/a (work management not initialized)")
		}
		return report
	}

	tasks, err := s.repo.LoadAll()
	if err != nil {
		report.fail(checkFiles, err.Error())
		return report
	}

	ids := make(map[string]bool, len(tasks))
	slugs := make(map[string]bool, len(tasks))
	filesOK, idsOK := true, true

	for _, t := range tasks {
		if err := Validate(t); err != nil {
			report.fail(checkFiles, err.Error())
			filesOK = false
			break
		}
		if ids[t.ID] {
			report.fail(checkFiles, "duplicate task id "+t.ID)
			idsOK = false
			break
		}
		ids[t.ID] = true
		if t.Status != StatusArchived {
			if slugs[t.Slug] {
				report.fail(checkFiles, "duplicate active task slug "+t.Slug)
				idsOK = false
				break
			}
			slugs[t.Slug] = true
		}
	}
	if filesOK && idsOK {
		report.pass(checkFiles, fmt.Sprintf("%d task(s)", len(tasks)))
	}

	goalsOK := true
	for _, t := range tasks {
		if t.GoalID == "" {
			continue
		}
		if _, err := s.goals.Load(t.GoalID); err != nil {
			report.fail(checkGoalRefs, t.ID+" references unknown goal "+t.GoalID)
			goalsOK = false
			break
		}
	}
	if goalsOK {
		report.pass(checkGoalRefs, "resolved")
	}

	assignmentsOK := true
	for _, t := range tasks {
		for _, agentID := range t.Assignment.AgentIDs {
			if _, err := s.resolveAgent(agentID); err != nil {
				report.fail(checkAssignments, t.ID+": "+err.Error())
				assignmentsOK = false
				break
			}
		}
		if !assignmentsOK {
			break
		}
	}
	if assignmentsOK {
		report.pass(checkAssignments, "resolved")
	}

	if err := s.ValidateDependencies(); err != nil {
		report.fail(checkDeps, err.Error())
	} else {
		report.pass(checkDeps, "no cycles")
	}

	acceptanceOK := true
	for _, t := range tasks {
		if t.Status == StatusCompleted && len(t.AcceptanceCriteria) == 0 {
			report.fail(checkAcceptance, t.ID+" completed without any recorded acceptance criteria")
			acceptanceOK = false
			break
		}
	}
	if acceptanceOK {
		report.pass(checkAcceptance, "consistent")
	}

	reviewOK := true
	for _, t := range tasks {
		if t.Review.ReviewerAgentID == "" {
			continue
		}
		if _, err := s.resolveAgent(t.Review.ReviewerAgentID); err != nil {
			report.fail(checkReview, t.ID+": "+err.Error())
			reviewOK = false
			break
		}
	}
	if reviewOK {
		report.pass(checkReview, "resolved")
	}

	cfg, err := s.repo.Ensure()
	if err != nil {
		report.fail(checkCapacity, err.Error())
	} else {
		capacityOK := true
		counts := make(map[string]int)
		for _, t := range tasks {
			if !t.Status.Active() {
				continue
			}
			for _, a := range t.Assignment.AgentIDs {
				counts[a]++
			}
		}
		for agentID, count := range counts {
			if count > cfg.Limits.MaximumActiveTasksPerAgent {
				report.fail(checkCapacity, fmt.Sprintf("%s has %d active tasks, over the limit of %d",
					agentID, count, cfg.Limits.MaximumActiveTasksPerAgent))
				capacityOK = false
				break
			}
		}
		if capacityOK {
			report.pass(checkCapacity, "within limits")
		}
	}

	idx, err := s.repo.LoadIndex()
	if err != nil {
		report.fail(checkIndex, err.Error())
	} else if len(idx.Tasks) != len(tasks) {
		report.fail(checkIndex, fmt.Sprintf("index has %d entries, %d task files exist", len(idx.Tasks), len(tasks)))
	} else {
		report.pass(checkIndex, fmt.Sprintf("%d entries", len(idx.Tasks)))
	}

	return report
}

func (r *ValidationReport) pass(name, detail string) {
	r.Checks = append(r.Checks, Check{Name: name, OK: true, Detail: detail})
}

func (r *ValidationReport) fail(name, detail string) {
	r.Checks = append(r.Checks, Check{Name: name, OK: false, Detail: detail})
}
