package run

// EffectiveStatus is the single source of truth for "what should a human
// (or a JSON consumer, or a resume-eligibility check) be told this run's
// status is." A run's classified work Outcome — once one has been
// assigned, live or by reconciliation — always wins over the lifecycle
// Status: a process can exit zero (Status: succeeded, a fact about the
// process) while the work itself still needs a human
// (intervention_required) or produced nothing (no_changes). A run with no
// Outcome yet (still prepared/approved/running, or a genuinely finished
// legacy run written before Outcome existed) falls back to its lifecycle
// Status.
//
// Every command that displays or decides on a run's status — show, status,
// validate, resume, list, status aggregation, JSON output — must call this
// rather than reading Status or Result.Outcome separately: reading them
// separately is exactly how display and resume eligibility disagreed
// before this existed.
func EffectiveStatus(r Run) string {
	if r.Result.Outcome != "" {
		return string(r.Result.Outcome)
	}
	return string(r.Status)
}

// EffectiveResumable reports whether a run can be resumed, based on its
// EffectiveStatus rather than raw lifecycle Status alone — a run whose
// lifecycle Status is still the legacy "succeeded" (written before
// Outcome existed, or never reconciled) is resumable exactly when its
// effective status says the work is not actually finished.
func EffectiveResumable(r Run) bool {
	switch EffectiveStatus(r) {
	case string(StatusFailed), string(StatusStopped),
		string(OutcomeInterventionRequired), string(OutcomeNoChanges):
		return true
	default:
		return false
	}
}
