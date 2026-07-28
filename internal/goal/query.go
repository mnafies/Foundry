package goal

import "sort"

// Filter narrows a listing.
type Filter struct {
	Status    string
	Priority  string
	Milestone string
	Owner     string
	Label     string
}

// List returns the goals matching a filter, in deterministic display order:
// open statuses before closed ones, then priority, then target date, then
// title.
func (s *Service) List(filter Filter) ([]Goal, error) {
	if _, err := s.repo.Ensure(); err != nil {
		return nil, err
	}
	goals, err := s.repo.LoadAll()
	if err != nil {
		return nil, err
	}

	matches := make([]Goal, 0, len(goals))
	for _, g := range goals {
		switch {
		case filter.Status != "" && string(g.Status) != filter.Status:
		case filter.Priority != "" && string(g.Priority) != filter.Priority:
		case filter.Milestone != "" && g.Timeframe.Milestone != filter.Milestone:
		case filter.Owner != "" && g.Owner.AgentID != filter.Owner:
		case filter.Label != "" && !hasLabel(g.Labels, filter.Label):
		default:
			matches = append(matches, g)
		}
	}
	Sort(matches)
	return matches, nil
}

// Show resolves a goal by ID or slug.
func (s *Service) Show(reference string) (Goal, error) {
	if _, err := s.repo.Ensure(); err != nil {
		return Goal{}, err
	}
	return s.repo.Find(reference)
}

func hasLabel(labels []string, want string) bool {
	for _, l := range labels {
		if l == want {
			return true
		}
	}
	return false
}

// statusRank orders statuses for display: work in flight first.
func statusRank(status Status) int {
	switch status {
	case StatusActive:
		return 0
	case StatusPaused:
		return 1
	case StatusDraft:
		return 2
	case StatusAchieved:
		return 3
	case StatusCancelled:
		return 4
	case StatusArchived:
		return 5
	default:
		return 6
	}
}

// priorityRank orders priorities for display: most important first.
func priorityRank(p Priority) int {
	switch p {
	case PriorityCritical:
		return 0
	case PriorityHigh:
		return 1
	case PriorityMedium:
		return 2
	case PriorityLow:
		return 3
	default:
		return 4
	}
}

// Sort orders goals deterministically for display.
func Sort(goals []Goal) {
	sort.SliceStable(goals, func(i, j int) bool {
		a, b := goals[i], goals[j]
		if statusRank(a.Status) != statusRank(b.Status) {
			return statusRank(a.Status) < statusRank(b.Status)
		}
		if priorityRank(a.Priority) != priorityRank(b.Priority) {
			return priorityRank(a.Priority) < priorityRank(b.Priority)
		}
		at, bt := a.Timeframe.TargetDate, b.Timeframe.TargetDate
		switch {
		case at != nil && bt != nil && !at.Equal(*bt):
			return at.Before(*bt)
		case at != nil && bt == nil:
			return true
		case at == nil && bt != nil:
			return false
		}
		if a.Title != b.Title {
			return a.Title < b.Title
		}
		return a.ID < b.ID
	})
}
