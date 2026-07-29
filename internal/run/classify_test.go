package run

import (
	"errors"
	"testing"
)

func TestClassifyExitZeroWithChangesSucceeds(t *testing.T) {
	result := classify(ClassifyInput{ExitCode: 0, ChangedFiles: 1, Expect: RepositoryChangesRequired})
	if result.Outcome != OutcomeSucceeded {
		t.Errorf("Outcome = %s, want succeeded", result.Outcome)
	}
}

func TestClassifyExitZeroWithInteractionSignalRequiresIntervention(t *testing.T) {
	result := classify(ClassifyInput{
		ExitCode:     0,
		ChangedFiles: 0,
		Expect:       RepositoryChangesRequired,
		Interaction:  InteractionSignal{Detected: true, Reason: "Claude asked for approval"},
	})
	if result.Outcome != OutcomeInterventionRequired {
		t.Errorf("Outcome = %s, want intervention_required", result.Outcome)
	}
	if result.InterventionReason == "" {
		t.Error("InterventionReason is empty")
	}
}

func TestClassifyExitZeroNoChangesOnChangeRequiredTaskIsNoChanges(t *testing.T) {
	result := classify(ClassifyInput{ExitCode: 0, ChangedFiles: 0, Commits: 0, Expect: RepositoryChangesRequired})
	if result.Outcome != OutcomeNoChanges {
		t.Errorf("Outcome = %s, want no_changes", result.Outcome)
	}
}

func TestClassifyExitZeroNoChangesOnOptionalTaskSucceeds(t *testing.T) {
	result := classify(ClassifyInput{ExitCode: 0, ChangedFiles: 0, Commits: 0, Expect: RepositoryChangesOptional})
	if result.Outcome != OutcomeSucceeded {
		t.Errorf("Outcome = %s, want succeeded", result.Outcome)
	}
}

func TestClassifyNonZeroExitFails(t *testing.T) {
	result := classify(ClassifyInput{ExitCode: 1, Expect: RepositoryChangesRequired})
	if result.Outcome != OutcomeFailed {
		t.Errorf("Outcome = %s, want failed", result.Outcome)
	}
}

func TestClassifyWaitErrorFails(t *testing.T) {
	result := classify(ClassifyInput{ExitCode: 0, WaitErr: errors.New("boom"), Expect: RepositoryChangesRequired})
	if result.Outcome != OutcomeFailed {
		t.Errorf("Outcome = %s, want failed", result.Outcome)
	}
}

func TestClassifyTimeoutWinsOverEverythingElse(t *testing.T) {
	result := classify(ClassifyInput{
		TimedOut: true, ExitCode: 0, ChangedFiles: 5, Expect: RepositoryChangesRequired,
		Interaction: InteractionSignal{Detected: true},
	})
	if result.Outcome != OutcomeTimedOut {
		t.Errorf("Outcome = %s, want timed_out", result.Outcome)
	}
}

func TestClassifyCommitsAloneCountAsAChange(t *testing.T) {
	result := classify(ClassifyInput{ExitCode: 0, ChangedFiles: 0, Commits: 1, Expect: RepositoryChangesRequired})
	if result.Outcome != OutcomeSucceeded {
		t.Errorf("Outcome = %s, want succeeded (a commit with no file diff still counts)", result.Outcome)
	}
}
