package agent

import (
	"fmt"
	"sort"
	"strings"
)

// Roster is a set of agents indexed for hierarchy questions.
//
// Every reporting question — who manages whom, does this change create a
// cycle, who reports to an agent being fired — is answered here, once, rather
// than re-derived by each command.
type Roster struct {
	agents []Agent
	byID   map[string]Agent
	bySlug map[string]Agent
}

// NewRoster indexes a set of agents.
func NewRoster(agents []Agent) *Roster {
	roster := &Roster{
		agents: append([]Agent(nil), agents...),
		byID:   make(map[string]Agent, len(agents)),
		bySlug: make(map[string]Agent, len(agents)),
	}
	for _, a := range agents {
		roster.byID[a.ID] = a
		// A terminated agent keeps its file but must not shadow a live agent
		// that reuses its slug.
		if existing, taken := roster.bySlug[a.Slug]; !taken || !existing.Employed() {
			roster.bySlug[a.Slug] = a
		}
	}
	return roster
}

// All returns every agent, in stable order.
func (r *Roster) All() []Agent {
	out := append([]Agent(nil), r.agents...)
	Sort(out)
	return out
}

// Len reports how many agents are on the roster.
func (r *Roster) Len() int { return len(r.agents) }

// ByID looks an agent up by identifier.
func (r *Roster) ByID(id string) (Agent, bool) {
	a, ok := r.byID[id]
	return a, ok
}

// Find resolves an agent by ID or slug, which is what every CLI argument
// accepts.
func (r *Roster) Find(reference string) (Agent, bool) {
	reference = strings.TrimSpace(reference)
	if a, ok := r.byID[reference]; ok {
		return a, true
	}
	a, ok := r.bySlug[reference]
	return a, ok
}

// ActiveCount reports how many agents consume capacity.
func (r *Roster) ActiveCount() int {
	var n int
	for _, a := range r.agents {
		if a.Counts() {
			n++
		}
	}
	return n
}

// SlugTaken reports whether an employed agent other than exclude already uses
// a slug. Terminated agents release their slug.
func (r *Roster) SlugTaken(slug, excludeID string) bool {
	for _, a := range r.agents {
		if a.ID == excludeID || !a.Employed() {
			continue
		}
		if a.Slug == slug {
			return true
		}
	}
	return false
}

// DirectReports returns the agents managed by an agent.
func (r *Roster) DirectReports(id string) []Agent {
	var reports []Agent
	for _, a := range r.agents {
		if a.ReportsTo == id {
			reports = append(reports, a)
		}
	}
	Sort(reports)
	return reports
}

// ActiveReports returns the employed agents managed by an agent — the ones
// that must be dealt with before their manager is terminated.
func (r *Roster) ActiveReports(id string) []Agent {
	var reports []Agent
	for _, a := range r.DirectReports(id) {
		if a.Employed() {
			reports = append(reports, a)
		}
	}
	return reports
}

// WouldCycle reports whether making agent report to manager would create a
// loop in the reporting hierarchy.
//
// The walk is bounded by the roster size, so even an already-corrupt file
// cannot spin here.
func (r *Roster) WouldCycle(agentID, managerID string) bool {
	if managerID == "" {
		return false
	}
	if managerID == agentID {
		return true
	}

	seen := map[string]bool{agentID: true}
	current := managerID

	for steps := 0; steps <= len(r.agents)+1; steps++ {
		if current == "" {
			return false
		}
		if seen[current] {
			return true
		}
		seen[current] = true

		manager, ok := r.byID[current]
		if !ok {
			return false
		}
		current = manager.ReportsTo
	}
	return true
}

// DetectCycle returns the first reporting cycle found, as a readable path, or
// an empty string when the hierarchy is sound.
func (r *Roster) DetectCycle() string {
	const (
		unvisited = 0
		visiting  = 1
		done      = 2
	)

	state := make(map[string]int, len(r.agents))
	var path []string

	var walk func(id string) string
	walk = func(id string) string {
		switch state[id] {
		case visiting:
			// Trim the path to the cycle itself.
			for i, seen := range path {
				if seen == id {
					return strings.Join(append(append([]string(nil), path[i:]...), id), " → ")
				}
			}
			return strings.Join(append(path, id), " → ")
		case done:
			return ""
		}

		state[id] = visiting
		path = append(path, id)

		if manager, ok := r.byID[id]; ok && manager.ReportsTo != "" {
			if cycle := walk(manager.ReportsTo); cycle != "" {
				return cycle
			}
		}

		path = path[:len(path)-1]
		state[id] = done
		return ""
	}

	for _, a := range r.All() {
		if cycle := walk(a.ID); cycle != "" {
			return cycle
		}
	}
	return ""
}

// CheckManager validates a proposed reporting relationship.
func (r *Roster) CheckManager(agentID, managerID string) (Agent, error) {
	manager, ok := r.byID[managerID]
	if !ok {
		return Agent{}, fmt.Errorf("%w: no agent %q to report to", ErrInvalidAgent, managerID)
	}
	if manager.Status != StatusActive {
		return Agent{}, fmt.Errorf("%w: %s is %s and cannot manage agents",
			ErrInvalidAgent, manager.Name, manager.Status)
	}
	if managerID == agentID {
		return Agent{}, fmt.Errorf("%w: an agent cannot report to itself", ErrInvalidAgent)
	}
	if r.WouldCycle(agentID, managerID) {
		return Agent{}, fmt.Errorf("%w: %s → %s", ErrReportingCycle, agentID, managerID)
	}
	return manager, nil
}

// Sort orders agents deterministically: employed before terminated, then by
// department, role, name and ID, so any two runs print the same list.
func Sort(agents []Agent) {
	sort.SliceStable(agents, func(i, j int) bool {
		a, b := agents[i], agents[j]
		if rank(a.Status) != rank(b.Status) {
			return rank(a.Status) < rank(b.Status)
		}
		if a.Department != b.Department {
			return a.Department < b.Department
		}
		if a.Role != b.Role {
			return a.Role < b.Role
		}
		if a.Name != b.Name {
			return a.Name < b.Name
		}
		return a.ID < b.ID
	})
}

func rank(status Status) int {
	switch status {
	case StatusActive:
		return 0
	case StatusInactive:
		return 1
	case StatusSuspended:
		return 2
	default:
		return 3
	}
}
