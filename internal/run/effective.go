package run

// EffectiveStatus is the single source of truth for "what should a human
// (or a JSON consumer, or a resume-eligibility check) be told this run's
// status is."
//
// Lifecycle Status and work Outcome are different axes and must not be
// conflated: Status says what Foundry itself did to a run (prepared it,
// started it, stopped it, cleaned it up); Outcome says what the provider's
// work amounted to (succeeded, needed a human, produced nothing). A
// lifecycle state that represents something happening TO the run —
// starting, running, stopping, stopped, timed_out, failed, cancelled,
// cleaned, invalid — is always authoritative and is returned as-is,
// regardless of whatever Outcome happens to still be recorded from when
// the process last finished. "cleaned", in particular, must never be
// papered over by a stale "succeeded" Outcome from before cleanup ran.
//
// The one deliberate exception is the legacy shape this resolver exists to
// fix: a run whose lifecycle Status is still the bare "succeeded" (the
// process exited zero and nothing has happened to the run since) can have
// an Outcome that says the work was not actually finished —
// intervention_required or no_changes. Only in that specific combination
// does Outcome override Status; every other lifecycle state wins outright.
//
// Every command that displays or decides on a run's status — show, status,
// validate, resume, list, status aggregation, JSON output — must call this
// rather than reading Status or Result.Outcome separately: reading them
// separately is exactly how display and resume eligibility disagreed
// before this existed.
func EffectiveStatus(r Run) string {
	if r.Status != StatusSucceeded {
		return string(r.Status)
	}
	switch r.Result.Outcome {
	case OutcomeInterventionRequired, OutcomeNoChanges:
		return string(r.Result.Outcome)
	default:
		return string(r.Status)
	}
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
