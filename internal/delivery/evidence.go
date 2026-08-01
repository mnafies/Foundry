package delivery

import (
	"context"

	"github.com/mnafies/foundry/internal/run"
	"github.com/mnafies/foundry/internal/task"
)

// buildEvidence assembles a delivery's bounded evidence package from a
// run's own (possibly freshly refreshed) evidence and its linked task —
// never an unbounded copy of logs, only paths and bounded summaries, and
// never a claim that acceptance criteria are verified.
func (s *Service) buildEvidence(ctx context.Context, r run.Run, t task.Task, refresh bool) (Evidence, error) {
	ev, err := s.runs.Evidence(ctx, r.ID, run.EvidenceOptions{Refresh: refresh})
	if err != nil {
		return Evidence{}, err
	}

	acceptance := string(r.Result.Acceptance)
	if acceptance == "" {
		acceptance = string(run.AcceptanceUnverified)
	}

	return Evidence{
		Provider:  r.Execution.Provider,
		AgentSlug: r.Agent.Slug,

		ChangedFiles: ev.ChangedFiles,
		DiffStat:     ev.DiffStat,
		Commits:      ev.Commits,

		RecordedTests: append([]string{}, ev.Tests...),

		ProcessExitCode: r.Execution.ExitCode,
		WorkOutcome:     string(r.Result.Outcome),
		Acceptance:      acceptance,

		ReviewRequired:     t.Review.Required,
		AcceptanceCriteria: t.AcceptanceCriteria,

		StdoutLogPath: ev.StdoutLog,
		StderrLogPath: ev.StderrLog,

		CapturedAt: s.clock.Now().UTC(),
	}, nil
}
