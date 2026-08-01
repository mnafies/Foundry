package delivery

import (
	"context"
	"fmt"
	"strings"

	"github.com/mnafies/foundry/internal/git"
	"github.com/mnafies/foundry/internal/id"
	"github.com/mnafies/foundry/internal/memory"
	"github.com/mnafies/foundry/internal/run"
	"github.com/mnafies/foundry/internal/task"
)

// PrepareOptions describes a delivery preparation request.
type PrepareOptions struct {
	TargetBranch    string
	Reviewer        string
	RefreshEvidence bool

	// AdoptExisting reconstructs an audit delivery record from a run that
	// is already integrated, its task already completed, or its worktree
	// already cleaned — the backward-compatible path for work done before
	// delivery records existed. It never re-merges, re-completes, or
	// recreates a worktree; it only records what already happened.
	AdoptExisting bool
}

// PrepareResult reports a completed preparation.
type PrepareResult struct {
	Delivery Delivery `json:"delivery"`
	Warnings []string `json:"warnings"`
}

// Prepare validates a run is deliverable, assembles its evidence package,
// and records a new delivery in status "prepared" (or, for an adopted
// delivery, whatever coherent status its already-observed reality implies).
// It never requests review, never merges, never completes the task, and
// never pushes — preparing a delivery is not performing it.
func (s *Service) Prepare(ctx context.Context, runRef string, opts PrepareOptions) (PrepareResult, error) {
	if _, err := s.repo.Ensure(); err != nil {
		return PrepareResult{}, err
	}
	rt, err := s.runtime()
	if err != nil {
		return PrepareResult{}, err
	}

	r, err := s.runs.Show(runRef)
	if err != nil {
		return PrepareResult{}, err
	}

	if existing, err := s.repo.ByRun(r.ID); err != nil {
		return PrepareResult{}, err
	} else if len(existing) > 0 {
		return PrepareResult{}, fmt.Errorf("%w: run %s already has delivery %s", ErrAlreadyExists, r.ID, existing[0].ID)
	}

	result := PrepareResult{Warnings: []string{}}

	if !opts.AdoptExisting {
		if r.Result.Outcome != run.OutcomeSucceeded {
			return PrepareResult{}, fmt.Errorf("%w: run %s work outcome is %s, not succeeded", ErrRunNotDeliverable, r.ID, r.Result.Outcome)
		}
		if r.Status != run.StatusSucceeded && r.Status != run.StatusCleaned {
			return PrepareResult{}, fmt.Errorf("%w: run %s lifecycle is %s", ErrRunNotDeliverable, r.ID, r.Status)
		}
		if len(r.Result.ChangedFiles) == 0 && len(r.Result.Commits) == 0 {
			return PrepareResult{}, fmt.Errorf("%w: run %s", ErrNoRepositoryChanges, r.ID)
		}
	}

	shown, err := s.tasks.Show(r.TaskID)
	if err != nil {
		return PrepareResult{}, err
	}
	t := shown.Task
	if !opts.AdoptExisting {
		switch t.Status {
		case task.StatusCompleted, task.StatusCancelled, task.StatusArchived:
			return PrepareResult{}, fmt.Errorf("%w: task %s is %s; pass --adopt-existing to record an audit delivery", ErrTaskNotReviewable, t.ID, t.Status)
		}
		if t.Status != task.StatusInProgress && t.Status != task.StatusInReview {
			result.Warnings = append(result.Warnings, fmt.Sprintf("task %s is %s, not in_progress", t.ID, t.Status))
		}
	}

	targetBranch := strings.TrimSpace(opts.TargetBranch)
	if targetBranch == "" {
		targetBranch = rt.Project.Repository.DefaultBranch
	}
	if targetBranch == "" {
		targetBranch = "main"
	}

	worktrees := git.NewWorktreeManager(s.gitInspector())
	if !opts.AdoptExisting {
		if exists, err := worktrees.BranchExists(ctx, r.Git.Branch); err != nil || !exists {
			return PrepareResult{}, fmt.Errorf("%w: %s", ErrSourceBranchMissing, r.Git.Branch)
		}
	}
	targetExists, err := worktrees.BranchExists(ctx, targetBranch)
	if err != nil || !targetExists {
		return PrepareResult{}, fmt.Errorf("%w: %s", ErrTargetBranchMissing, targetBranch)
	}

	sourceHead := r.Git.HeadCommit
	if sourceHead == "" {
		if head, err := s.branchHead(ctx, r.Git.Branch); err == nil {
			sourceHead = head
		} else {
			sourceHead = r.Git.BaseCommit
		}
	}

	reviewer := strings.TrimSpace(opts.Reviewer)
	if reviewer == "" {
		reviewer = t.Review.ReviewerAgentID
	}
	humanReview := reviewer == "human" || reviewer == ""

	ev, err := s.buildEvidence(ctx, r, t, opts.RefreshEvidence)
	if err != nil {
		return PrepareResult{}, err
	}
	if !opts.AdoptExisting && !opts.RefreshEvidence && len(ev.ChangedFiles) == 0 && len(r.Result.ChangedFiles) > 0 {
		return PrepareResult{}, fmt.Errorf("%w: pass --refresh-evidence to recompute", ErrEvidenceStale)
	}

	now := s.clock.Now().UTC()
	deliveryID := s.ids.NewID(id.PrefixDelivery)
	d := New(deliveryID, r.ID, t.ID, now)
	d.GoalID = t.GoalID
	d.PlanID = r.PlanID
	d.Source = SourceRef{Branch: r.Git.Branch, BaseCommit: r.Git.BaseCommit, HeadCommit: sourceHead}
	d.Target = TargetRef{Branch: targetBranch}
	d.Review = ReviewState{
		Required:    t.Review.Required,
		Status:      "pending",
		ReviewerID:  reviewer,
		HumanReview: humanReview,
	}
	d.Evidence = ev
	d.Adopted = opts.AdoptExisting

	if opts.AdoptExisting {
		s.applyAdoptedState(ctx, &d, r, t, targetBranch, sourceHead)
	}

	if err := s.repo.Save(d); err != nil {
		return PrepareResult{}, err
	}
	dir, err := s.repo.DeliveryDir(d.ID)
	if err != nil {
		return PrepareResult{}, err
	}
	eventType := "prepared"
	if opts.AdoptExisting {
		eventType = "adopted"
	}
	_ = AppendEvent(dir, Event{Time: now, Type: eventType, TaskID: t.ID, Message: "Delivery " + eventType + " for run " + r.ID})

	all, _ := s.repo.LoadAll()
	if len(all) <= 1 {
		s.rememberOnceForDelivery(rt, &result.Warnings, memory.Fact, d.ID, memory.Input{
			Title:   "First delivery prepared",
			Content: fmt.Sprintf("Delivery %s was prepared for run %s (task %s).", d.ID, r.ID, t.ID),
			Tags:    []string{"delivery", "prepared"},
			Source:  memory.SourceAgent,
		})
	}

	result.Delivery = d
	return result, nil
}

// applyAdoptedState reconstructs coherent derived delivery state from a run
// and task that already reached integration/completion/cleanup outside the
// delivery workflow. It only records what it observes — it never merges,
// never completes the task, and never recreates a worktree.
func (s *Service) applyAdoptedState(ctx context.Context, d *Delivery, r run.Run, t task.Task, targetBranch, sourceHead string) {
	d.Status = StatusPrepared

	if sourceHead != "" {
		if ancestor, err := s.isAncestor(ctx, sourceHead, targetBranch); err == nil && ancestor {
			now := d.UpdatedAt
			d.Integration = IntegrationState{
				Status: "integrated", Strategy: "no_ff", AlreadyIntegrated: true, IntegratedAt: &now,
			}
			d.Target.IntegrationCommit = ""
			if head, err := s.branchHead(ctx, targetBranch); err == nil {
				d.Target.PostIntegrationCommit = head
			}
			d.Status = StatusIntegrated
		}
	}

	if t.Review.Status == task.ReviewApproved {
		d.Review.Status = "approved"
		d.Review.ApprovedAt = t.Review.ReviewedAt
		d.Review.Summary = t.Review.Summary
		if t.Review.ReviewerAgentID != "" {
			d.Review.ReviewerID = t.Review.ReviewerAgentID
			d.Review.HumanReview = false
		}
		if d.Status == StatusPrepared {
			d.Status = StatusApproved
		}
	}

	if d.Integration.Status == "integrated" {
		now := d.UpdatedAt
		d.Verification = VerificationState{Status: "verified", DiffCheck: "adopted", Adopted: true, VerifiedAt: &now}
		d.Status = StatusVerified
	}

	if t.Status == task.StatusCompleted {
		d.Completion = CompletionState{
			Status: "completed", CompletedAt: t.CompletedAt, CompletedBy: t.Result.CompletedBy, Summary: t.Result.Summary,
		}
		d.Status = StatusCompleted
	}

	if r.Status == run.StatusCleaned {
		now := d.UpdatedAt
		d.Cleanup = CleanupState{Status: "cleaned", WorktreeRemoved: true, CleanedAt: &now}
		d.Status = StatusCleaned
	}
}
