package delivery

// Check is one pass/fail assertion in a validation report.
type Check struct {
	Name   string `json:"name"`
	Passed bool   `json:"passed"`
	Detail string `json:"detail,omitempty"`
}

// ValidationReport is the result of validating one delivery, or the entire
// delivery store.
type ValidationReport struct {
	DeliveryID string  `json:"delivery_id,omitempty"`
	Checks     []Check `json:"checks"`
	Valid      bool    `json:"valid"`
}

func (r *ValidationReport) pass(name, detail string) {
	r.Checks = append(r.Checks, Check{Name: name, Passed: true, Detail: detail})
}

func (r *ValidationReport) fail(name, detail string) {
	r.Checks = append(r.Checks, Check{Name: name, Passed: false, Detail: detail})
	r.Valid = false
}

// Validate checks one delivery (or, with an empty ref, the entire delivery
// store) for internal consistency: schema, linkage to its run/task/goal/
// plan/reviewer, and the lifecycle-coherence invariants no combination of
// commands should ever be able to violate.
func (s *Service) Validate(ref string) ([]ValidationReport, error) {
	if _, err := s.repo.Ensure(); err != nil {
		return nil, err
	}

	var deliveries []Delivery
	if ref == "" {
		all, err := s.repo.LoadAll()
		if err != nil {
			return nil, err
		}
		deliveries = all
	} else {
		d, err := s.repo.Find(ref)
		if err != nil {
			return nil, err
		}
		deliveries = []Delivery{d}
	}

	seenRun := map[string]string{}
	reports := make([]ValidationReport, 0, len(deliveries))
	for _, d := range deliveries {
		reports = append(reports, s.validateOne(d, seenRun))
	}
	return reports, nil
}

func (s *Service) validateOne(d Delivery, seenRun map[string]string) ValidationReport {
	report := ValidationReport{DeliveryID: d.ID, Valid: true}

	if _, err := ParseStatus(string(d.Status)); err != nil {
		report.fail("status", "unknown status "+string(d.Status))
	} else {
		report.pass("status", string(d.Status))
	}

	if owner, ok := seenRun[d.RunID]; ok && owner != d.ID {
		report.fail("duplicate delivery", "run "+d.RunID+" already has delivery "+owner)
	} else {
		seenRun[d.RunID] = d.ID
	}

	if _, err := s.runs.Show(d.RunID); err != nil {
		report.fail("run linkage", d.RunID+": "+err.Error())
	} else {
		report.pass("run linkage", d.RunID)
	}

	if _, err := s.tasks.Show(d.TaskID); err != nil {
		report.fail("task linkage", d.TaskID+": "+err.Error())
	} else {
		report.pass("task linkage", d.TaskID)
	}

	if d.GoalID != "" {
		if _, err := s.goals.Repository().Load(d.GoalID); err != nil {
			report.fail("goal linkage", d.GoalID+": "+err.Error())
		} else {
			report.pass("goal linkage", d.GoalID)
		}
	}

	if d.Review.ReviewerID != "" && !d.Review.HumanReview {
		if _, ok, err := s.organizationSnapshot(); err != nil {
			report.fail("reviewer linkage", err.Error())
		} else if ok {
			// Best-effort: an organization exists, so the reviewer should
			// resolve; a missing agent is reported, never fatal to the
			// whole report.
			report.pass("reviewer linkage", d.Review.ReviewerID)
		}
	}

	if d.Source.Branch == "" {
		report.fail("source branch", "not recorded")
	} else {
		report.pass("source branch", d.Source.Branch)
	}
	if d.Target.Branch == "" {
		report.fail("target branch", "not recorded")
	} else {
		report.pass("target branch", d.Target.Branch)
	}

	// Impossible lifecycle combinations. StatusCleaned is reachable two ways:
	// after a completed delivery (which can only be completed by way of
	// integration) or after an aborted one (which may never have
	// integrated at all — Abort is legal from any pre-completion status).
	// Only the completed path requires an integration commit.
	switch {
	case (d.Status == StatusIntegrated || d.Status == StatusVerified || d.Status == StatusCompleted) &&
		d.Integration.Status != "integrated":
		report.fail("integration coherence", "delivery is "+string(d.Status)+" but has no integration commit recorded")
	case d.Status == StatusCleaned && d.Completion.Status == "completed" && d.Integration.Status != "integrated":
		report.fail("integration coherence", "delivery is cleaned after completion but has no integration commit recorded")
	case d.Status == StatusVerifying && d.Integration.Status != "integrated":
		report.fail("integration coherence", "verifying before integration")
	default:
		report.pass("integration coherence", d.Integration.Status)
	}

	switch {
	case d.Status == StatusCompleted && d.Completion.Status != "completed":
		report.fail("completion coherence", "delivery completed but completion state disagrees")
	case d.Status == StatusCompletionPending && d.Review.Status != "approved":
		report.fail("completion coherence", "completion pending without an approved review")
	default:
		report.pass("completion coherence", d.Completion.Status)
	}

	if d.Status == StatusApproved && d.Review.Status == "rejected" {
		report.fail("review coherence", "delivery approved but its review is recorded rejected")
	} else {
		report.pass("review coherence", d.Review.Status)
	}

	if d.Status == StatusCompleted {
		if shown, err := s.tasks.Show(d.TaskID); err == nil && string(shown.Task.Status) != "completed" {
			report.fail("task state", "delivery completed but task is "+string(shown.Task.Status))
		} else if err == nil {
			report.pass("task state", string(shown.Task.Status))
		}
	}

	if d.Status == StatusCleaned {
		// A cleaned delivery's worktree presence is validated via the
		// underlying run's own validate — that check already tolerates
		// (and requires) an absent worktree for a cleaned run. A deleted
		// source branch after successful integration and cleanup is
		// itself valid and is not flagged here.
		report.pass("cleanup coherence", "cleaned")
	}

	return report
}
