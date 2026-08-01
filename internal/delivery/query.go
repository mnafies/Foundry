package delivery

import (
	"context"
	"sort"
)

// ListFilter narrows List results. An empty filter returns every delivery.
type ListFilter struct {
	Status       Status
	TaskID       string
	RunID        string
	ReviewerID   string
	TargetBranch string
}

// statusPriority orders deliveries for List: actively-in-motion statuses
// first (an operator scanning the list wants to see what needs attention
// before what is already settled), newest first within each group.
var statusPriority = map[Status]int{
	StatusIntegrating:       1,
	StatusVerifying:         2,
	StatusInReview:          3,
	StatusSubmitted:         4,
	StatusApproved:          5,
	StatusCompletionPending: 6,
	StatusPrepared:          7,
	StatusChangesRequested:  8,
	StatusIntegrated:        9,
	StatusVerified:          10,
	StatusCompleted:         11,
	StatusCleanupPending:    12,
	StatusCleaned:           13,
	StatusAborted:           14,
	StatusInvalid:           15,
}

// List returns deliveries ordered by lifecycle priority (in-flight first),
// newest first within each group, optionally narrowed by filter.
func (s *Service) List(filter ListFilter) ([]Delivery, error) {
	if _, err := s.repo.Ensure(); err != nil {
		return nil, err
	}
	all, err := s.repo.LoadAll()
	if err != nil {
		return nil, err
	}

	out := make([]Delivery, 0, len(all))
	for _, d := range all {
		if filter.Status != "" && d.Status != filter.Status {
			continue
		}
		if filter.TaskID != "" && d.TaskID != filter.TaskID {
			continue
		}
		if filter.RunID != "" && d.RunID != filter.RunID {
			continue
		}
		if filter.ReviewerID != "" && d.Review.ReviewerID != filter.ReviewerID {
			continue
		}
		if filter.TargetBranch != "" && d.Target.Branch != filter.TargetBranch {
			continue
		}
		out = append(out, d)
	}

	sort.SliceStable(out, func(i, j int) bool {
		pi, pj := statusPriority[out[i].Status], statusPriority[out[j].Status]
		if pi != pj {
			return pi < pj
		}
		return out[i].CreatedAt.After(out[j].CreatedAt)
	})
	return out, nil
}

// Show returns one delivery by ID or the literal "latest".
func (s *Service) Show(ref string) (Delivery, error) {
	if _, err := s.repo.Ensure(); err != nil {
		return Delivery{}, err
	}
	return s.repo.Find(ref)
}

// StatusView reports a delivery's current lifecycle state, optionally
// refreshed against live Git/run/task state.
type StatusView struct {
	Delivery Delivery `json:"delivery"`
}

// StatusOptions narrows a Status call.
type StatusOptions struct {
	// Refresh re-derives Git-facing fields (source head, target head, and
	// ancestry) from the repository, without mutating the delivery record
	// on disk. Without it, Status is purely a read of what is already
	// stored — read-only commands never write memory or delivery state.
	Refresh bool
}

// Status reports a delivery's current lifecycle state. Without --refresh
// this is a plain read; with it, derived Git information is recomputed for
// display only — the delivery record on disk is never written by Status.
func (s *Service) Status(ctx context.Context, ref string, opts StatusOptions) (StatusView, error) {
	d, err := s.Show(ref)
	if err != nil {
		return StatusView{}, err
	}
	if opts.Refresh && d.Source.Branch != "" {
		if head, err := s.branchHead(ctx, d.Source.Branch); err == nil {
			d.Source.HeadCommit = head
		}
	}
	return StatusView{Delivery: d}, nil
}
