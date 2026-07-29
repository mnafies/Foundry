package run

// ClassifyInput carries everything the evidence-aware success policy needs.
// It is a plain struct specifically so classification is a pure function,
// testable without a process, a worktree, or a provider.
type ClassifyInput struct {
	TimedOut     bool
	WaitErr      error
	ExitCode     int
	Interaction  InteractionSignal
	ChangedFiles int
	Commits      int
	Expect       string // Expectations.RepositoryChanges: "required" or "optional"
}

// ClassifyResult is the decision: the work outcome, and — when it is not a
// plain success — why.
type ClassifyResult struct {
	Outcome            Outcome
	InterventionReason string
	Summary            string
}

// classify implements the evidence-aware success policy: an exit code of
// zero is necessary but never sufficient on its own. Order of checks
// matters — a timeout or a stop always wins regardless of what the process
// printed or changed, and an interaction request is checked before changed
// files, since a provider can print a permission request and still exit
// zero having touched nothing.
func classify(in ClassifyInput) ClassifyResult {
	switch {
	case in.TimedOut:
		return ClassifyResult{Outcome: OutcomeTimedOut, Summary: "provider execution exceeded its timeout"}
	case in.WaitErr != nil:
		return ClassifyResult{Outcome: OutcomeFailed, Summary: in.WaitErr.Error()}
	case in.ExitCode != 0:
		return ClassifyResult{Outcome: OutcomeFailed, Summary: "provider exited with a non-zero code"}
	case in.Interaction.Detected:
		return ClassifyResult{
			Outcome:            OutcomeInterventionRequired,
			InterventionReason: in.Interaction.Reason,
			Summary:            in.Interaction.Reason,
		}
	case in.ChangedFiles > 0 || in.Commits > 0:
		return ClassifyResult{Outcome: OutcomeSucceeded, Summary: "provider exited zero and produced a repository change"}
	case in.Expect == RepositoryChangesOptional:
		return ClassifyResult{Outcome: OutcomeSucceeded, Summary: "provider exited zero; no repository change expected for this task type"}
	default:
		return ClassifyResult{Outcome: OutcomeNoChanges, Summary: "provider exited zero but made no repository change, and one was expected"}
	}
}
