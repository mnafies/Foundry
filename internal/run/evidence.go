package run

import (
	"context"
	"path/filepath"
	"strings"
	"time"

	"github.com/mnafies/foundry/internal/git"
	"github.com/mnafies/foundry/internal/storage"
)

// Evidence is what run evidence captures about a run — everything an
// approver needs to judge the work without running the provider again.
type Evidence struct {
	Version int `yaml:"version" json:"version"`

	RunID  string `yaml:"run_id" json:"run_id"`
	TaskID string `yaml:"task_id" json:"task_id"`

	BaseCommit   string   `yaml:"base_commit" json:"base_commit"`
	HeadCommit   string   `yaml:"head_commit" json:"head_commit"`
	ChangedFiles []string `yaml:"changed_files,omitempty" json:"changed_files,omitempty"`
	DiffStat     string   `yaml:"diff_stat,omitempty" json:"diff_stat,omitempty"`
	Commits      []string `yaml:"commits,omitempty" json:"commits,omitempty"`

	Provider string `yaml:"provider" json:"provider"`
	ExitCode *int   `yaml:"exit_code" json:"exit_code"`

	// EnvironmentKeys names which allowlisted environment variables were
	// present when the provider ran — names only, never values. This is
	// metadata about the run's environment, not a record of the (always
	// fully inherited) environment the subprocess actually received.
	EnvironmentKeys []string `yaml:"environment_keys,omitempty" json:"environment_keys,omitempty"`

	StartedAt  *time.Time `yaml:"started_at" json:"started_at"`
	FinishedAt *time.Time `yaml:"finished_at" json:"finished_at"`

	StdoutLog string `yaml:"stdout_log" json:"stdout_log"`
	StderrLog string `yaml:"stderr_log" json:"stderr_log"`

	// Tests is evidence only — the names or commands the operator says were
	// run, never something Foundry executes itself.
	Tests []string `yaml:"tests,omitempty" json:"tests,omitempty"`

	Notes []string `yaml:"notes,omitempty" json:"notes,omitempty"`

	CapturedAt time.Time `yaml:"captured_at" json:"captured_at"`
}

// EvidenceOptions narrows an evidence capture.
type EvidenceOptions struct {
	// Refresh recomputes the Git-derived fields even if evidence.yaml
	// already exists.
	Refresh bool

	// AddTest records a test name/command as evidence. It is never
	// executed — only stored as a claim the operator is making.
	AddTest string

	AddNote string
}

// Evidence captures (or updates) a run's evidence.yaml.
func (s *Service) Evidence(ctx context.Context, ref string, opts EvidenceOptions) (Evidence, error) {
	cfg, err := s.repo.Ensure()
	if err != nil {
		return Evidence{}, err
	}
	run, err := s.repo.Find(ref)
	if err != nil {
		return Evidence{}, err
	}
	dir, err := s.repo.RunDir(run.ID)
	if err != nil {
		return Evidence{}, err
	}
	path := filepath.Join(dir, EvidenceFile)

	var ev Evidence
	if existing, err := loadEvidence(path); err == nil {
		ev = existing
	}
	ev.Version = 1
	ev.RunID = run.ID
	ev.TaskID = run.TaskID
	ev.Provider = run.Execution.Provider
	ev.ExitCode = run.Execution.ExitCode
	ev.StartedAt = run.Execution.StartedAt
	ev.FinishedAt = run.Execution.FinishedAt
	ev.EnvironmentKeys = run.Execution.EnvironmentKeys
	ev.StdoutLog = Rel(StdoutFile)
	ev.StderrLog = Rel(StderrFile)

	if ev.BaseCommit == "" || opts.Refresh {
		ev.BaseCommit = run.Git.BaseCommit

		if worktreeAbs, err := storage.SafeJoin(s.root, run.Git.Worktree); err == nil {
			if exists, _ := storage.Exists(worktreeAbs); exists {
				inspector := git.NewInspector(s.exec, worktreeAbs)
				if cfg.Evidence.CaptureGitStatus {
					if head, err := inspector.HeadCommit(ctx); err == nil {
						ev.HeadCommit = head
					}
				}
				if cfg.Evidence.CaptureChangedFiles {
					if files, err := inspector.ChangedFiles(ctx, run.Git.BaseCommit); err == nil {
						ev.ChangedFiles = files
					}
				}
				if cfg.Evidence.CaptureGitDiffStat {
					if stat, err := inspector.DiffStat(ctx, run.Git.BaseCommit); err == nil {
						ev.DiffStat = stat
					}
				}
				if commits, err := inspector.CommitsSince(ctx, run.Git.BaseCommit); err == nil {
					for _, c := range commits {
						ev.Commits = append(ev.Commits, c.Hash+" "+c.Subject)
					}
				}
			}
		}
	}

	if strings.TrimSpace(opts.AddTest) != "" {
		ev.Tests = append(ev.Tests, opts.AddTest)
	}
	if strings.TrimSpace(opts.AddNote) != "" {
		ev.Notes = append(ev.Notes, opts.AddNote)
	}

	ev.CapturedAt = s.clock.Now().UTC()
	if err := storage.WriteYAML(path, ev); err != nil {
		return Evidence{}, err
	}
	return ev, nil
}

func loadEvidence(path string) (Evidence, error) {
	var ev Evidence
	if exists, err := storage.Exists(path); err != nil || !exists {
		return Evidence{}, storage.ErrNotFound
	}
	if err := storage.ReadYAML(path, &ev); err != nil {
		return Evidence{}, err
	}
	return ev, nil
}

// Rel is a tiny convenience for storing a filename as itself: evidence.yaml
// records log paths relative to the run's own directory.
func Rel(name string) string { return name }
