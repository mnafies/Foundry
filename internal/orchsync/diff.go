package orchsync

import (
	"context"
	"sort"

	"github.com/mnafies/foundry/internal/orch"
)

// DriftEntry is one difference between Foundry, the last synchronisation and
// ORCH.
type DriftEntry struct {
	Kind      string `json:"kind"`
	Name      string `json:"name"`
	FoundryID string `json:"foundry_id,omitempty"`
	OrchID    string `json:"orch_id,omitempty"`
	Status    string `json:"status"`
	Detail    string `json:"detail"`
}

// Diff is a read-only drift report.
//
// It never resolves anything. Drift is information for a human deciding what
// should happen; silently reconciling it would make one of the two systems
// quietly authoritative.
type Diff struct {
	Status         string       `json:"status"`
	OrganizationID string       `json:"organization_id"`
	FoundryChanges int          `json:"foundry_changes"`
	OrchChanges    int          `json:"orch_changes"`
	Entries        []DriftEntry `json:"entries"`
}

// InSync reports whether Foundry and ORCH agree.
func (d Diff) InSync() bool { return d.Status == DriftInSync }

// Diff compares the organization, the recorded mappings and ORCH's state.
func (s *Service) Diff(ctx context.Context) (Diff, error) {
	config, err := s.repo.LoadConfig()
	if err != nil {
		return Diff{}, err
	}
	snapshot, err := s.organization(ctx, false)
	if err != nil {
		return Diff{}, err
	}
	mappings, err := s.repo.LoadMappings()
	if err != nil {
		return Diff{}, err
	}
	state, err := s.repo.LoadState()
	if err != nil {
		return Diff{}, err
	}

	capabilities, err := s.Capabilities(ctx)
	if err != nil {
		return Diff{}, err
	}
	remote, err := s.remoteState(ctx, capabilities)
	if err != nil {
		return Diff{}, err
	}

	desired := BuildDesired(snapshot, config)
	diff := Diff{OrganizationID: desired.OrganizationID}

	// Foundry side: what the organization now says versus what was synced.
	for _, a := range desired.Agents {
		mapping, mapped := mappings.AgentFor(a.FoundryID)
		switch {
		case !mapped || mapping.OrchAgentID == "":
			diff.add(DriftEntry{Kind: "agent", Name: a.Name, FoundryID: a.FoundryID,
				Status: DriftMissingInOrch, Detail: "not synchronized to ORCH yet"})
			diff.FoundryChanges++
		case !remote.HasAgent(mapping.OrchAgentID):
			diff.add(DriftEntry{Kind: "agent", Name: a.Name, FoundryID: a.FoundryID, OrchID: mapping.OrchAgentID,
				Status: DriftOrch, Detail: "the mapped ORCH agent no longer exists"})
			diff.OrchChanges++
		case mapping.Fingerprint != fingerprintAgent(a):
			diff.add(DriftEntry{Kind: "agent", Name: a.Name, FoundryID: a.FoundryID, OrchID: mapping.OrchAgentID,
				Status: DriftFoundry, Detail: "changed in Foundry since the last synchronization"})
			diff.FoundryChanges++
		}
	}

	for _, team := range desired.Teams {
		mapping, mapped := mappings.TeamFor(team.DepartmentSlug)
		switch {
		case !mapped || mapping.OrchTeamID == "":
			diff.add(DriftEntry{Kind: "team", Name: team.Name, FoundryID: team.DepartmentID,
				Status: DriftMissingInOrch, Detail: "not synchronized to ORCH yet"})
			diff.FoundryChanges++
		case !remote.HasTeam(mapping.OrchTeamID):
			diff.add(DriftEntry{Kind: "team", Name: team.Name, FoundryID: team.DepartmentID, OrchID: mapping.OrchTeamID,
				Status: DriftOrch, Detail: "the mapped ORCH team no longer exists"})
			diff.OrchChanges++
		case mapping.Fingerprint != fingerprintTeam(team):
			diff.add(DriftEntry{Kind: "team", Name: team.Name, FoundryID: team.DepartmentID, OrchID: mapping.OrchTeamID,
				Status: DriftFoundry, Detail: "changed in Foundry since the last synchronization"})
			diff.FoundryChanges++
		}
	}

	// ORCH side: entities Foundry did not create. They are reported and left
	// alone — pruning someone else's work is not Foundry's call.
	mapped := mappedOrchIDs(mappings)
	for _, a := range remote.Agents {
		if !mapped[a.ID] {
			diff.add(DriftEntry{Kind: "agent", Name: a.Name, OrchID: a.ID,
				Status: DriftExtraInOrch, Detail: "exists in ORCH but is not managed by Foundry; left untouched"})
			diff.OrchChanges++
		}
	}
	for _, team := range remote.Teams {
		if !mapped[team.ID] {
			diff.add(DriftEntry{Kind: "team", Name: team.Name, OrchID: team.ID,
				Status: DriftExtraInOrch, Detail: "exists in ORCH but is not managed by Foundry; left untouched"})
			diff.OrchChanges++
		}
	}

	diff.Status = classify(diff, state)
	sort.SliceStable(diff.Entries, func(i, j int) bool {
		if diff.Entries[i].Kind != diff.Entries[j].Kind {
			return diff.Entries[i].Kind < diff.Entries[j].Kind
		}
		return diff.Entries[i].Name < diff.Entries[j].Name
	})
	return diff, nil
}

func (d *Diff) add(entry DriftEntry) { d.Entries = append(d.Entries, entry) }

// classify reduces the entries to one verdict.
func classify(diff Diff, state State) string {
	switch {
	case state.LastSyncID == "" && len(diff.Entries) > 0:
		return DriftFoundry
	case diff.FoundryChanges > 0 && diff.OrchChanges > 0:
		return DriftBoth
	case diff.FoundryChanges > 0:
		return DriftFoundry
	case diff.OrchChanges > 0:
		return DriftOrch
	default:
		return DriftInSync
	}
}

func mappedOrchIDs(mappings Mappings) map[string]bool {
	ids := make(map[string]bool, len(mappings.Agents)+len(mappings.Teams))
	for _, mapping := range mappings.Agents {
		if mapping.OrchAgentID != "" {
			ids[mapping.OrchAgentID] = true
		}
	}
	for _, mapping := range mappings.Teams {
		if mapping.OrchTeamID != "" {
			ids[mapping.OrchTeamID] = true
		}
	}
	return ids
}

// StatusSummary is the integration's status view. It is distinct from a plan's
// Summary, which counts operations.
type StatusSummary struct {
	Initialized bool   `json:"initialized"`
	Status      string `json:"status"`

	// OrchVersion is the ORCH version this integration was last
	// synchronized with — a fact recorded in state.yaml at the time of the
	// last "orch init" or "orch sync", never overwritten merely by reading
	// status. It answers "what did we sync against", not "what is running
	// on this machine right now".
	OrchVersion string `json:"orch_version"`

	// InstalledVersion is the ORCH version currently detected on this host,
	// populated only when refresh is requested (a live, read-only "orch
	// --version" probe). It is empty — rendered as "unavailable" by callers
	// — when refresh was not requested or the probe failed, which is a
	// distinct, honest state from "no ORCH was ever synchronized".
	InstalledVersion string `json:"installed_version,omitempty"`

	Workspace    string            `json:"workspace"`
	Direction    string            `json:"direction"`
	LastPlanID   string            `json:"last_plan_id"`
	LastSyncID   string            `json:"last_sync_id"`
	Teams        int               `json:"teams"`
	Agents       int               `json:"agents"`
	Drift        string            `json:"drift"`
	Capabilities orch.Capabilities `json:"capabilities"`
	Detail       string            `json:"detail,omitempty"`
}

// Status summarises the integration for "foundry orch status" and for the
// project-wide status command.
func (s *Service) Status(ctx context.Context, refresh bool) (StatusSummary, error) {
	initialized, err := s.Initialized()
	if err != nil {
		return StatusSummary{}, err
	}
	if !initialized {
		return StatusSummary{Status: StatusNotInitialized, Detail: "run: foundry orch init"}, nil
	}

	config, err := s.repo.LoadConfig()
	if err != nil {
		return StatusSummary{Initialized: true, Status: StatusInvalid, Detail: err.Error()}, nil
	}
	state, err := s.repo.LoadState()
	if err != nil {
		return StatusSummary{Initialized: true, Status: StatusInvalid, Detail: err.Error()}, nil
	}
	mappings, err := s.repo.LoadMappings()
	if err != nil {
		return StatusSummary{Initialized: true, Status: StatusInvalid, Detail: err.Error()}, nil
	}

	summary := StatusSummary{
		Initialized: true,
		Status:      state.Status,
		OrchVersion: state.OrchVersion,
		Workspace:   config.Workspace.OrchDirectory,
		Direction:   config.Synchronization.Direction,
		LastPlanID:  state.LastPlanID,
		LastSyncID:  state.LastSyncID,
		Teams:       countTeamMappings(mappings.Teams),
		Agents:      countMappings(mappings.Agents),
		Drift:       state.Drift.Status,
	}

	if refresh {
		capabilities, err := s.Capabilities(ctx)
		if err != nil {
			summary.Status = StatusDegraded
			summary.Detail = err.Error()
			return summary, nil
		}
		summary.Capabilities = capabilities
		// The currently-installed version is reported alongside the
		// synchronized one, never in place of it: a stale sync is a fact
		// worth seeing, not something a status read should paper over.
		summary.InstalledVersion = capabilities.Version

		diff, err := s.Diff(ctx)
		if err == nil {
			summary.Drift = diff.Status
			if !diff.InSync() && summary.Status == StatusSynchronized {
				summary.Status = StatusOutOfSync
			}
		}
	}
	return summary, nil
}
