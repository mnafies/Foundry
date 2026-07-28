package workplan

import (
	"sort"

	"github.com/mnafies/foundry/internal/orchsync"
	"github.com/mnafies/foundry/internal/organization"
)

// Filter narrows a plan listing.
type Filter struct {
	Goal   string
	Status string
}

// List returns plans matching a filter, newest first.
func (s *Service) List(filter Filter) ([]Plan, error) {
	plans, err := s.plans.LoadAll()
	if err != nil {
		return nil, err
	}
	matches := make([]Plan, 0, len(plans))
	for _, p := range plans {
		switch {
		case filter.Goal != "" && p.GoalID != filter.Goal:
		case filter.Status != "" && string(p.Status) != filter.Status:
		default:
			matches = append(matches, p)
		}
	}
	sort.SliceStable(matches, func(i, j int) bool {
		return matches[i].CreatedAt.After(matches[j].CreatedAt)
	})
	return matches, nil
}

// Show resolves a plan by ID or "latest".
func (s *Service) Show(reference string) (Plan, error) {
	return s.plans.Find(reference)
}

// Stale reports whether a plan's fingerprints no longer match the current
// goal, task, organization and ORCH mapping state. It never regenerates the
// plan: staleness is reported, not silently repaired.
func (s *Service) Stale(p Plan) (bool, error) {
	g, err := s.goals.Load(p.GoalID)
	if err != nil {
		return true, nil
	}
	tasks, err := s.tasks.ByGoal(p.GoalID)
	if err != nil {
		return true, err
	}

	var orgAgents organization.Snapshot
	orgService := organization.NewService(s.root, organization.Options{})
	if ok, _ := orgService.Initialized(); ok {
		if snap, err := orgService.Load(); err == nil {
			orgAgents = snap
		}
	}

	var mappings orchsync.Mappings
	orchService := orchsync.NewService(s.root, orchsync.Options{})
	if ok, _ := orchService.Repository().Initialized(); ok {
		if loaded, err := orchService.Repository().LoadMappings(); err == nil {
			mappings = loaded
		}
	}

	current := Source{
		GoalFingerprint:         goalFingerprint(g),
		TaskFingerprint:         taskFingerprint(tasks),
		OrganizationFingerprint: organizationFingerprint(orgAgents.Agents),
		OrchMappingFingerprint:  orchMappingFingerprint(mappings),
	}
	return current != p.Source, nil
}
