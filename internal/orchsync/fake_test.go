package orchsync

import (
	"context"
	"fmt"
	"sync"

	"github.com/mnafies/foundry/internal/orch"
)

// fakeAdapter is a deterministic in-memory ORCH.
//
// It exists so every test in this package runs without ORCH installed, without
// a network, and without touching a real workspace — and so failures can be
// injected on demand, which a real backend will not do to order.
type fakeAdapter struct {
	mu sync.Mutex

	capabilities orch.Capabilities
	inspectErr   error

	teams  []orch.RemoteTeam
	agents []orch.RemoteAgent

	// failCreateAgent and failCreateTeam fail the nth matching call, counting
	// from one, so partial failure is reproducible.
	failCreateAgent map[string]error
	failCreateTeam  map[string]error

	// calls records every mutation, so a test can prove that a dry run or a
	// refused sync touched nothing.
	calls []string

	nextID int
}

func newFakeAdapter() *fakeAdapter {
	return &fakeAdapter{
		capabilities: orch.Capabilities{
			Available:            true,
			Version:              "1.0.31",
			WorkspaceInitialized: true,
			Commands:             []string{"agent", "team", "goal", "task", "status", "init"},
			Adapters:             []string{"claude", "opencode", "codex", "cursor", "pi", "grok", "antigravity", "shell"},
			Teams:                true,
			Agents:               true,
			Goals:                true,
			Tasks:                true,
		},
		failCreateAgent: map[string]error{},
		failCreateTeam:  map[string]error{},
	}
}

func (f *fakeAdapter) Inspect(context.Context, string) (orch.Capabilities, error) {
	if f.inspectErr != nil {
		return orch.Capabilities{}, f.inspectErr
	}
	return f.capabilities, nil
}

func (f *fakeAdapter) Initialize(_ context.Context, _ string, spec orch.InitSpec) (orch.InitResult, error) {
	if spec.Skip {
		return orch.InitResult{Skipped: true}, nil
	}
	f.record("initialize")
	return orch.InitResult{Initialized: true, Detail: "fake workspace"}, nil
}

func (f *fakeAdapter) ListTeams(context.Context, string) ([]orch.RemoteTeam, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]orch.RemoteTeam(nil), f.teams...), nil
}

func (f *fakeAdapter) ListAgents(context.Context, string) ([]orch.RemoteAgent, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]orch.RemoteAgent(nil), f.agents...), nil
}

func (f *fakeAdapter) CreateAgent(_ context.Context, _ string, spec orch.AgentSpec) (orch.RemoteAgent, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.calls = append(f.calls, "create_agent:"+spec.Name)
	if err, failing := f.failCreateAgent[spec.Name]; failing {
		return orch.RemoteAgent{}, err
	}

	f.nextID++
	created := orch.RemoteAgent{
		ID:      fmt.Sprintf("agt_fake%02d", f.nextID),
		Name:    spec.Name,
		Adapter: spec.Adapter,
		Role:    spec.Role,
		Status:  "idle",
	}
	f.agents = append(f.agents, created)
	return created, nil
}

func (f *fakeAdapter) CreateTeam(_ context.Context, _ string, spec orch.TeamSpec) (orch.RemoteTeam, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.calls = append(f.calls, "create_team:"+spec.Name)
	if err, failing := f.failCreateTeam[spec.Name]; failing {
		return orch.RemoteTeam{}, err
	}
	// The real ORCH refuses a team without a lead; the fake must too, or the
	// tests would not exercise the ordering the backend actually requires.
	if spec.LeadAgentID == "" {
		return orch.RemoteTeam{}, fmt.Errorf("%w: a team needs a lead agent", orch.ErrCapabilityMissing)
	}

	f.nextID++
	created := orch.RemoteTeam{
		ID:          fmt.Sprintf("team_fake%02d", f.nextID),
		Name:        spec.Name,
		Description: spec.Description,
		Status:      "active",
		LeadAgentID: spec.LeadAgentID,
		MemberIDs:   append([]string{spec.LeadAgentID}, spec.MemberAgentIDs...),
	}
	f.teams = append(f.teams, created)
	return created, nil
}

func (f *fakeAdapter) JoinTeam(_ context.Context, _, teamID, agentID string) error {
	f.record("join:" + teamID + ":" + agentID)
	return nil
}

func (f *fakeAdapter) DisableAgent(_ context.Context, _, agentID string) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.calls = append(f.calls, "disable:"+agentID)
	for i, a := range f.agents {
		if a.ID == agentID {
			f.agents[i].Status = "disabled"
		}
	}
	return nil
}

func (f *fakeAdapter) record(call string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, call)
}

// mutations returns the mutating calls made so far.
func (f *fakeAdapter) mutations() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.calls...)
}

// removeAgent simulates someone deleting an agent inside ORCH.
func (f *fakeAdapter) removeAgent(id string) {
	f.mu.Lock()
	defer f.mu.Unlock()

	kept := f.agents[:0]
	for _, a := range f.agents {
		if a.ID != id {
			kept = append(kept, a)
		}
	}
	f.agents = kept
}

// addForeignAgent simulates an agent created in ORCH that Foundry never made.
func (f *fakeAdapter) addForeignAgent(name string) orch.RemoteAgent {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.nextID++
	created := orch.RemoteAgent{ID: fmt.Sprintf("agt_foreign%02d", f.nextID), Name: name, Adapter: "claude"}
	f.agents = append(f.agents, created)
	return created
}
