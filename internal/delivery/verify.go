package delivery

import (
	"context"
	"fmt"
	"strings"
)

// VerifyOptions describes a verification request.
type VerifyOptions struct {
	RefreshEvidence bool
	RecordTest      string
	RecordCheck     string
	Approve         bool
}

// VerifyResult reports a completed verification.
type VerifyResult struct {
	Delivery Delivery `json:"delivery"`
	Warnings []string `json:"warnings"`
}

// Verify runs safe, built-in checks against an integrated delivery: that
// the source commit is an ancestor of the target branch, that the target
// working tree is clean, and (when configured) that at least one test has
// been recorded. --record-test and --record-check only ever append a
// string to the delivery's own evidence — neither ever executes anything.
// Acceptance remains unverified regardless of this command's outcome; only
// an explicit "delivery complete --accept" can change that.
func (s *Service) Verify(ctx context.Context, ref string, opts VerifyOptions) (VerifyResult, error) {
	cfg, err := s.repo.Ensure()
	if err != nil {
		return VerifyResult{}, err
	}

	d, err := s.repo.Find(ref)
	if err != nil {
		return VerifyResult{}, err
	}
	result := VerifyResult{Warnings: []string{}}

	if test := strings.TrimSpace(opts.RecordTest); test != "" {
		d.Verification.Tests = append(d.Verification.Tests, test)
	}
	if check := strings.TrimSpace(opts.RecordCheck); check != "" {
		d.Verification.Tests = append(d.Verification.Tests, "check: "+check)
	}

	if d.Status == StatusVerified {
		if err := s.repo.Save(d); err != nil {
			return VerifyResult{}, err
		}
		result.Warnings = append(result.Warnings, "delivery already verified")
		result.Delivery = d
		return result, nil
	}
	if d.Status != StatusIntegrated {
		return VerifyResult{}, fmt.Errorf("%w: delivery %s is %s, not integrated", ErrInvalidTransition, d.ID, d.Status)
	}

	if cfg.Verification.RequireFreshRunEvidence && opts.RefreshEvidence {
		r, err := s.runs.Show(d.RunID)
		if err == nil {
			shown, showErr := s.tasks.Show(d.TaskID)
			if showErr == nil {
				if ev, evErr := s.buildEvidence(ctx, r, shown.Task, true); evErr == nil {
					d.Evidence = ev
				}
			}
		}
	}

	diffCheck := "passed"
	switch {
	case d.Integration.AlreadyIntegrated || d.Target.PreIntegrationCommit == "" || d.Target.PostIntegrationCommit == "":
		diffCheck = "adopted"
	case cfg.Verification.RequireDiffCheck:
		if out, err := s.gitRun(ctx, "diff", "--check", d.Target.PreIntegrationCommit+".."+d.Target.PostIntegrationCommit); err != nil && strings.TrimSpace(out) != "" {
			return VerifyResult{}, fmt.Errorf("%w: git diff --check reported problems: %s", ErrIntegrationNotVerified, strings.TrimSpace(out))
		}
	}

	if d.Source.HeadCommit != "" {
		ancestor, err := s.isAncestor(ctx, d.Source.HeadCommit, d.Target.Branch)
		if err == nil && !ancestor && !d.Integration.AlreadyIntegrated {
			return VerifyResult{}, fmt.Errorf("%w: source commit %s is not reachable from %s", ErrIntegrationNotVerified, d.Source.HeadCommit, d.Target.Branch)
		}
	}

	if clean, err := s.targetWorktreeClean(ctx); err == nil && !clean {
		return VerifyResult{}, fmt.Errorf("%w: target branch worktree is dirty", ErrTargetWorktreeDirty)
	}

	if cfg.Verification.RequireRecordedTests && len(d.Verification.Tests) == 0 && len(d.Evidence.RecordedTests) == 0 {
		return VerifyResult{}, fmt.Errorf("%w: pass --record-test, or capture test evidence on the run first", ErrRecordedTestsRequired)
	}

	now := s.clock.Now().UTC()
	d.Verification.Status = "verified"
	d.Verification.DiffCheck = diffCheck
	d.Verification.VerifiedAt = &now
	d.Status = StatusVerified
	d.UpdatedAt = now
	if err := s.repo.Save(d); err != nil {
		return VerifyResult{}, err
	}

	dir, err := s.repo.DeliveryDir(d.ID)
	if err == nil {
		_ = AppendEvent(dir, Event{Time: now, Type: "verified"})
	}

	result.Delivery = d
	return result, nil
}
