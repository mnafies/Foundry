package workplan

import (
	"fmt"

	"github.com/mnafies/foundry/internal/organization"
)

// Check is the verdict on one aspect of a plan.
type Check struct {
	Name   string `json:"name"`
	OK     bool   `json:"ok"`
	Detail string `json:"detail,omitempty"`
}

// ValidationReport is the outcome of inspecting one plan.
type ValidationReport struct {
	Checks []Check `json:"checks"`
	Stale  bool    `json:"stale"`
}

// Valid reports whether every structural check passed. Staleness is reported
// separately: a stale plan can still be structurally valid.
func (r ValidationReport) Valid() bool {
	for _, check := range r.Checks {
		if !check.OK {
			return false
		}
	}
	return len(r.Checks) > 0
}

// FirstFailure summarises the first structural problem.
func (r ValidationReport) FirstFailure() string {
	for _, check := range r.Checks {
		if !check.OK {
			return check.Name + ": " + check.Detail
		}
	}
	return ""
}

const (
	checkSchema    = "Plan schema"
	checkGoal      = "Goal linkage"
	checkTasks     = "Task linkage"
	checkAgents    = "Agent linkage"
	checkWaves     = "Wave ordering"
	checkConflicts = "Conflict consistency"
)

// Validate inspects one plan's structure and staleness.
func (s *Service) Validate(p Plan) ValidationReport {
	var report ValidationReport

	report.pass(checkSchema, fmt.Sprintf("version %d", p.Version))

	if _, err := s.goals.Load(p.GoalID); err != nil {
		report.fail(checkGoal, err.Error())
	} else {
		report.pass(checkGoal, p.GoalID)
	}

	seen := make(map[string]bool)
	tasksOK := true
	for _, wave := range p.Waves {
		for _, wt := range wave.Tasks {
			if seen[wt.TaskID] {
				report.fail(checkTasks, wt.TaskID+" appears in more than one wave")
				tasksOK = false
				break
			}
			seen[wt.TaskID] = true
			if _, err := s.tasks.Load(wt.TaskID); err != nil {
				report.fail(checkTasks, wt.TaskID+": "+err.Error())
				tasksOK = false
				break
			}
		}
		if !tasksOK {
			break
		}
	}
	if tasksOK {
		report.pass(checkTasks, fmt.Sprintf("%d task(s)", len(seen)))
	}

	agentsOK := true
	orgService := organization.NewService(s.root, organization.Options{})
	orgInitialized, _ := orgService.Initialized()
	var snapshot organization.Snapshot
	if orgInitialized {
		snapshot, _ = orgService.Load()
	}
	for _, wave := range p.Waves {
		for _, wt := range wave.Tasks {
			for _, agentID := range wt.AssignedAgents {
				if agentID == "" {
					continue
				}
				if !orgInitialized {
					report.fail(checkAgents, agentID+": no organization exists")
					agentsOK = false
					continue
				}
				if _, ok := snapshot.Roster().ByID(agentID); !ok {
					report.fail(checkAgents, agentID+": agent no longer exists")
					agentsOK = false
				}
			}
		}
	}
	if agentsOK {
		report.pass(checkAgents, "resolved")
	}

	wavesOK := true
	lastNumber := 0
	for _, wave := range p.Waves {
		if wave.Number <= lastNumber {
			report.fail(checkWaves, "wave numbering is not strictly increasing")
			wavesOK = false
			break
		}
		lastNumber = wave.Number
	}
	if wavesOK {
		report.pass(checkWaves, fmt.Sprintf("%d wave(s)", len(p.Waves)))
	}

	if p.Status == StatusInvalid && len(p.Conflicts) == 0 {
		report.fail(checkConflicts, "status is invalid but no conflicts are recorded")
	} else if p.Status == StatusReady && len(p.Conflicts) > 0 {
		report.fail(checkConflicts, "status is ready but conflicts are recorded")
	} else {
		report.pass(checkConflicts, fmt.Sprintf("%d conflict(s)", len(p.Conflicts)))
	}

	stale, err := s.Stale(p)
	if err == nil {
		report.Stale = stale
	}
	return report
}

func (r *ValidationReport) pass(name, detail string) {
	r.Checks = append(r.Checks, Check{Name: name, OK: true, Detail: detail})
}

func (r *ValidationReport) fail(name, detail string) {
	r.Checks = append(r.Checks, Check{Name: name, OK: false, Detail: detail})
}
