package goal

import (
	"fmt"
)

// Check is the verdict on one aspect of the goal store.
type Check struct {
	Name   string `json:"name"`
	OK     bool   `json:"ok"`
	Detail string `json:"detail,omitempty"`
}

// ValidationReport is the outcome of inspecting the whole goal store.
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
	checkFiles     = "Goal files"
	checkIDs       = "Goal identifiers"
	checkOwners    = "Goal owners"
	checkLifecycle = "Goal lifecycle"
	checkIndex     = "Indexes"
)

// Validate inspects every goal file and the derived index.
func (s *Service) Validate() ValidationReport {
	var report ValidationReport

	initialized, err := s.repo.Initialized()
	if err != nil {
		report.fail(checkFiles, err.Error())
		return report
	}
	if !initialized {
		report.pass(checkFiles, "0 goals (work management not initialized)")
		report.pass(checkIDs, "n/a")
		report.pass(checkOwners, "n/a")
		report.pass(checkLifecycle, "n/a")
		report.pass(checkIndex, "n/a")
		return report
	}

	goals, err := s.repo.LoadAll()
	if err != nil {
		report.fail(checkFiles, err.Error())
		return report
	}

	ids := make(map[string]bool, len(goals))
	slugs := make(map[string]bool, len(goals))
	filesOK, idsOK, ownersOK, lifecycleOK := true, true, true, true

	for _, g := range goals {
		if err := Validate(g); err != nil {
			report.fail(checkFiles, err.Error())
			filesOK = false
			break
		}
		if ids[g.ID] {
			report.fail(checkIDs, "duplicate goal id "+g.ID)
			idsOK = false
			break
		}
		ids[g.ID] = true
		if g.Open() {
			if slugs[g.Slug] {
				report.fail(checkIDs, "duplicate active goal slug "+g.Slug)
				idsOK = false
				break
			}
			slugs[g.Slug] = true
		}
	}
	if filesOK {
		report.pass(checkFiles, fmt.Sprintf("%d goal(s)", len(goals)))
	}
	if idsOK {
		report.pass(checkIDs, "no duplicates")
	}

	for _, g := range goals {
		if g.Owner.Type == OwnerAgent && g.Owner.AgentID != "" {
			if _, err := s.resolveOwner(g.Owner.AgentID); err != nil {
				report.fail(checkOwners, g.ID+": "+err.Error())
				ownersOK = false
				break
			}
		}
	}
	if ownersOK {
		report.pass(checkOwners, "resolved")
	}

	for _, g := range goals {
		if (g.Status == StatusAchieved || g.Status == StatusCancelled || g.Status == StatusArchived) && g.ClosedAt == nil && g.Status != StatusArchived {
			report.fail(checkLifecycle, g.ID+": closed status without closed_at")
			lifecycleOK = false
			break
		}
	}
	if lifecycleOK {
		report.pass(checkLifecycle, "consistent")
	}

	idx, err := s.repo.LoadIndex()
	if err != nil {
		report.fail(checkIndex, err.Error())
	} else if len(idx.Goals) != len(goals) {
		report.fail(checkIndex, fmt.Sprintf("index has %d entries, %d goal files exist", len(idx.Goals), len(goals)))
	} else {
		report.pass(checkIndex, fmt.Sprintf("%d entries", len(idx.Goals)))
	}

	return report
}

func (r *ValidationReport) pass(name, detail string) {
	r.Checks = append(r.Checks, Check{Name: name, OK: true, Detail: detail})
}

func (r *ValidationReport) fail(name, detail string) {
	r.Checks = append(r.Checks, Check{Name: name, OK: false, Detail: detail})
}
