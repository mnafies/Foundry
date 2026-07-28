package orchsync

import (
	"context"
	"fmt"
	"os"
	"time"

	"github.com/mnafies/foundry/internal/memory"
	"github.com/mnafies/foundry/internal/orch"
	"github.com/mnafies/foundry/internal/schema"
)

// SyncOptions are the choices made when applying a plan.
type SyncOptions struct {
	// PlanID pins a specific stored plan; empty uses the latest.
	PlanID string

	// Approve is required for any mutation. Without it the run is a rehearsal.
	Approve bool

	// DryRun applies nothing, whatever else is set.
	DryRun bool

	// ContinueOnError keeps applying after a failed operation instead of
	// stopping at the first one.
	ContinueOnError bool
}

// OperationResult is what happened to one planned operation.
type OperationResult struct {
	Sequence int    `yaml:"sequence" json:"sequence"`
	Type     string `yaml:"type" json:"type"`
	Name     string `yaml:"name" json:"name"`
	OrchID   string `yaml:"orch_id,omitempty" json:"orch_id,omitempty"`
	Status   string `yaml:"status" json:"status"`
	Detail   string `yaml:"detail,omitempty" json:"detail,omitempty"`
}

// Operation result statuses.
const (
	ResultApplied = "applied"
	ResultSkipped = "skipped"
	ResultFailed  = "failed"
)

// SyncResult is the durable record of a synchronisation.
type SyncResult struct {
	Version   int       `yaml:"version" json:"version"`
	ID        string    `yaml:"id" json:"id"`
	PlanID    string    `yaml:"plan_id" json:"plan_id"`
	StartedAt time.Time `yaml:"started_at" json:"started_at"`
	EndedAt   time.Time `yaml:"ended_at" json:"ended_at"`

	DryRun   bool   `yaml:"dry_run" json:"dry_run"`
	Snapshot string `yaml:"snapshot,omitempty" json:"snapshot,omitempty"`

	Applied int `yaml:"applied" json:"applied"`
	Skipped int `yaml:"skipped" json:"skipped"`
	Failed  int `yaml:"failed" json:"failed"`

	Operations []OperationResult `yaml:"operations" json:"operations"`
	Warnings   []string          `yaml:"warnings" json:"warnings"`
}

// Complete reports whether every applicable operation succeeded.
func (r SyncResult) Complete() bool { return r.Failed == 0 }

// Sync applies a plan to ORCH.
//
// Every safety rule is checked before anything is touched: a valid
// organization, a clean working tree, a fresh plan whose fingerprint still
// matches the organization, no unresolved conflicts, explicit approval, and an
// exclusive lock. Mutations then run in order, and the mapping file is written
// once at the end from what actually succeeded.
func (s *Service) Sync(ctx context.Context, opts SyncOptions) (SyncResult, error) {
	config, err := s.repo.LoadConfig()
	if err != nil {
		return SyncResult{}, err
	}
	rt, err := s.runtime()
	if err != nil {
		return SyncResult{}, err
	}

	snapshot, err := s.organization(ctx, config.Synchronization.RequireValidOrganization)
	if err != nil {
		return SyncResult{}, err
	}

	plan, err := s.repo.LoadPlan()
	if err != nil {
		return SyncResult{}, fmt.Errorf("%w: run \"foundry orch plan\" first", ErrPlanRequired)
	}
	if opts.PlanID != "" && plan.ID != opts.PlanID {
		return SyncResult{}, fmt.Errorf("%w: the stored plan is %s, not %s", ErrPlanRequired, plan.ID, opts.PlanID)
	}
	if plan.HasConflicts() {
		return SyncResult{}, fmt.Errorf(
			"%w: %d conflict(s) must be resolved; run \"foundry orch plan\" to see them",
			ErrPlanConflict, plan.Summary.Conflict)
	}

	// A plan describes a state of the world. If the organization has moved on,
	// applying it would write yesterday's intention.
	desired := BuildDesired(snapshot, config)
	if fingerprint := desired.Fingerprint(); fingerprint != plan.Fingerprint {
		return SyncResult{}, fmt.Errorf(
			"%w because the Foundry organization changed; run \"foundry orch plan\" again", ErrPlanStale)
	}
	if age := s.clock.Now().UTC().Sub(plan.CreatedAt); age > planAge {
		return SyncResult{}, fmt.Errorf(
			"%w: it was created %s ago; run \"foundry orch plan\" again", ErrPlanStale, age.Round(time.Hour))
	}

	if config.Synchronization.RequireCleanGit && !opts.DryRun && opts.Approve {
		clean, err := s.gitClean(ctx)
		if err == nil && !clean {
			return SyncResult{}, fmt.Errorf(
				"%w: commit or stash your changes so a synchronization can be told apart from your own work",
				ErrDirtyWorkingTree)
		}
	}

	if !opts.Approve && !opts.DryRun {
		return SyncResult{}, fmt.Errorf(
			"%w: re-run with --approve to apply %d operation(s), or --dry-run to rehearse",
			ErrApprovalRequired, len(plan.Applicable()))
	}

	capabilities, err := s.Capabilities(ctx)
	if err != nil {
		return SyncResult{}, err
	}
	if !opts.DryRun && !capabilities.Ready() {
		return SyncResult{}, fmt.Errorf(
			"%w: ORCH is not ready (available=%t, workspace=%t); run \"foundry orch init\"",
			orch.ErrCapabilityMissing, capabilities.Available, capabilities.WorkspaceInitialized)
	}

	now := s.clock.Now().UTC()
	result := SyncResult{
		Version: schema.Version, ID: s.ids.NewID(PrefixSync), PlanID: plan.ID,
		StartedAt: now, DryRun: opts.DryRun, Warnings: []string{},
	}

	mappings, err := s.repo.LoadMappings()
	if err != nil {
		return SyncResult{}, err
	}
	remote, err := s.remoteState(ctx, capabilities)
	if err != nil {
		return SyncResult{}, err
	}

	// A rehearsal reports what would happen and touches nothing at all.
	if opts.DryRun {
		for _, operation := range plan.Operations {
			status, detail := ResultSkipped, "dry run"
			if operation.Applies() {
				detail = "would " + operation.Type
			}
			result.Operations = append(result.Operations, OperationResult{
				Sequence: operation.Sequence, Type: operation.Type,
				Name: operation.TargetName, Status: status, Detail: detail,
			})
			result.Skipped++
		}
		result.EndedAt = s.clock.Now().UTC()
		return result, nil
	}

	// Only one synchronisation may run at a time.
	lock, err := Acquire(s.repo.Layout().LocksPath(), result.ID, os.Getpid(), hostname(), now)
	if err != nil {
		return SyncResult{}, err
	}
	defer lock.Release()

	state, err := s.repo.LoadState()
	if err != nil {
		return SyncResult{}, err
	}
	snapshotDir, err := s.repo.Snapshot(now, result.ID, mappings, state, remote)
	if err != nil {
		return SyncResult{}, err
	}
	result.Snapshot = snapshotDir

	applier := &applier{
		service:  s,
		desired:  desired,
		mappings: mappings,
		remote:   remote,
		result:   &result,
	}
	applyErr := applier.run(ctx, plan, opts)

	// Whatever happened, the mappings that did succeed are persisted: a
	// partial synchronisation must leave behind enough to re-plan from.
	if err := s.repo.SaveMappings(applier.mappings); err != nil {
		return result, err
	}
	result.EndedAt = s.clock.Now().UTC()
	if err := s.repo.SaveSync(result); err != nil {
		return result, err
	}

	if err := s.touchState(func(state *State) {
		ended := result.EndedAt
		state.LastSyncID = result.ID
		state.LastSyncAt = &ended
		state.OrchVersion = capabilities.Version
		state.Synchronized = Synchronized{
			OrganizationID:        snapshot.Organization.Organization.ID,
			OrganizationUpdatedAt: &snapshot.Organization.Organization.UpdatedAt,
			AgentCount:            countMappings(applier.mappings.Agents),
			TeamCount:             countTeamMappings(applier.mappings.Teams),
			Fingerprint:           plan.Fingerprint,
		}
		switch {
		case result.Failed > 0:
			state.Status = StatusOutOfSync
			state.Drift = DriftState{Status: DriftFoundry, FoundryChanges: result.Failed}
		default:
			state.Status = StatusSynchronized
			state.Drift = DriftState{Status: DriftInSync}
		}
	}); err != nil {
		return result, err
	}

	if result.Applied > 0 && result.Failed == 0 {
		s.remember(rt, &result.Warnings, memory.Fact, memory.Input{
			Title:   "ORCH synchronized with the Foundry organization",
			Content: fmt.Sprintf("%d operation(s) applied against ORCH %s: %d agents and %d teams now mirror the Foundry organization.", result.Applied, capabilities.Version, countMappings(applier.mappings.Agents), countTeamMappings(applier.mappings.Teams)),
			Tags:    []string{"orch", "synchronization"},
			Source:  memory.SourceAgent,
		})
	}

	if applyErr != nil {
		return result, applyErr
	}
	return result, nil
}

// applier executes a plan's operations against ORCH.
type applier struct {
	service  *Service
	desired  Desired
	mappings Mappings
	remote   RemoteState
	result   *SyncResult

	// createdAgents maps Foundry agent IDs to the ORCH IDs created in this
	// run, so a team can name a lead that was created moments earlier.
	createdAgents map[string]string
}

func (a *applier) run(ctx context.Context, plan Plan, opts SyncOptions) error {
	a.createdAgents = make(map[string]string)

	for _, operation := range plan.Operations {
		if !operation.Applies() {
			a.record(operation, ResultSkipped, operation.Reason)
			continue
		}

		if err := a.apply(ctx, operation); err != nil {
			a.record(operation, ResultFailed, err.Error())
			if !opts.ContinueOnError {
				return fmt.Errorf("%w: stopped at operation %d (%s): %w",
					ErrPartialSync, operation.Sequence, operation.Type, err)
			}
			continue
		}
	}

	if a.result.Failed > 0 {
		return fmt.Errorf("%w: %d of %d operation(s) failed",
			ErrPartialSync, a.result.Failed, a.result.Applied+a.result.Failed)
	}
	return nil
}

func (a *applier) apply(ctx context.Context, operation Operation) error {
	switch operation.Type {
	case OpCreateAgent, OpUpdateAgent:
		return a.applyAgent(ctx, operation)
	case OpCreateTeam, OpUpdateTeam:
		return a.applyTeam(ctx, operation)
	case OpDisableAgent:
		if err := a.service.adapter.DisableAgent(ctx, a.service.root, operation.OrchID); err != nil {
			return err
		}
		a.setAgentStatus(operation.FoundryID, MappingTerminated)
		a.record(operation, ResultApplied, "stood down in ORCH")
		return nil
	default:
		a.record(operation, ResultSkipped, operation.Reason)
		return nil
	}
}

func (a *applier) applyAgent(ctx context.Context, operation Operation) error {
	desired, ok := a.desiredAgent(operation.FoundryID)
	if !ok {
		return fmt.Errorf("the planned agent %s is no longer in the organization", operation.FoundrySlug)
	}

	// ORCH offers no agent update, so a changed agent is re-created and the
	// previous one is left in place rather than deleted. Nothing Foundry did
	// not create is ever removed.
	created, err := a.service.adapter.CreateAgent(ctx, a.service.root, orch.AgentSpec{
		Name:           desired.Name,
		Adapter:        desired.Adapter,
		Role:           desired.RoleText,
		ApprovalPolicy: ApprovalPolicy,
	})
	if err != nil {
		return err
	}

	a.createdAgents[desired.FoundryID] = created.ID
	a.upsertAgentMapping(desired, created)
	a.record(operation, ResultApplied, "created ORCH agent "+created.ID)
	return nil
}

func (a *applier) applyTeam(ctx context.Context, operation Operation) error {
	desired, ok := a.desiredTeam(operation.FoundrySlug)
	if !ok {
		return fmt.Errorf("the planned team %s is no longer in the organization", operation.FoundrySlug)
	}

	lead := a.orchAgentID(desired.LeadFoundryAgentID)
	if lead == "" {
		return fmt.Errorf("ORCH requires a lead agent for team %q, and none of its members are synchronized", desired.Name)
	}

	members := make([]string, 0, len(desired.MemberFoundryAgentIDs))
	for _, member := range desired.MemberFoundryAgentIDs {
		if id := a.orchAgentID(member); id != "" && id != lead {
			members = append(members, id)
		}
	}

	created, err := a.service.adapter.CreateTeam(ctx, a.service.root, orch.TeamSpec{
		Name:           desired.Name,
		Description:    desired.Description,
		LeadAgentID:    lead,
		MemberAgentIDs: members,
	})
	if err != nil {
		return err
	}

	a.upsertTeamMapping(desired, created)
	a.record(operation, ResultApplied, "created ORCH team "+created.ID)
	return nil
}

// orchAgentID resolves a Foundry agent to its ORCH identifier, preferring one
// created in this run.
func (a *applier) orchAgentID(foundryID string) string {
	if id, ok := a.createdAgents[foundryID]; ok {
		return id
	}
	if mapping, ok := a.mappings.AgentFor(foundryID); ok && a.remote.HasAgent(mapping.OrchAgentID) {
		return mapping.OrchAgentID
	}
	return ""
}

func (a *applier) desiredAgent(foundryID string) (DesiredAgent, bool) {
	for _, candidate := range a.desired.Agents {
		if candidate.FoundryID == foundryID {
			return candidate, true
		}
	}
	return DesiredAgent{}, false
}

func (a *applier) desiredTeam(slug string) (DesiredTeam, bool) {
	for _, candidate := range a.desired.Teams {
		if candidate.DepartmentSlug == slug {
			return candidate, true
		}
	}
	return DesiredTeam{}, false
}

func (a *applier) upsertAgentMapping(desired DesiredAgent, created orch.RemoteAgent) {
	now := a.service.clock.Now().UTC()
	mapping := AgentMapping{
		FoundryAgentID:   desired.FoundryID,
		FoundryAgentSlug: desired.Slug,
		OrchAgentID:      created.ID,
		OrchAgentName:    created.Name,
		Provider:         string(desired.Provider),
		Adapter:          desired.Adapter,
		Role:             desired.Role,
		Team:             desired.Department,
		SyncStatus:       MappingSynced,
		Fingerprint:      fingerprintAgent(desired),
		LastSyncedAt:     &now,
	}

	for i, existing := range a.mappings.Agents {
		if existing.FoundryAgentID == desired.FoundryID {
			a.mappings.Agents[i] = mapping
			return
		}
	}
	a.mappings.Agents = append(a.mappings.Agents, mapping)
}

func (a *applier) upsertTeamMapping(desired DesiredTeam, created orch.RemoteTeam) {
	now := a.service.clock.Now().UTC()
	mapping := TeamMapping{
		FoundryDepartmentID:   desired.DepartmentID,
		FoundryDepartmentSlug: desired.DepartmentSlug,
		OrchTeamID:            created.ID,
		OrchTeamName:          created.Name,
		SyncStatus:            MappingSynced,
		Fingerprint:           fingerprintTeam(desired),
		LastSyncedAt:          &now,
	}

	for i, existing := range a.mappings.Teams {
		if existing.FoundryDepartmentSlug == desired.DepartmentSlug {
			a.mappings.Teams[i] = mapping
			return
		}
	}
	a.mappings.Teams = append(a.mappings.Teams, mapping)
}

func (a *applier) setAgentStatus(foundryID, status string) {
	for i, mapping := range a.mappings.Agents {
		if mapping.FoundryAgentID == foundryID {
			a.mappings.Agents[i].SyncStatus = status
			return
		}
	}
}

func (a *applier) record(operation Operation, status, detail string) {
	a.result.Operations = append(a.result.Operations, OperationResult{
		Sequence: operation.Sequence, Type: operation.Type, Name: operation.TargetName,
		OrchID: operation.OrchID, Status: status, Detail: detail,
	})
	switch status {
	case ResultApplied:
		a.result.Applied++
	case ResultFailed:
		a.result.Failed++
	default:
		a.result.Skipped++
	}
}

func countMappings(agents []AgentMapping) int {
	var n int
	for _, mapping := range agents {
		if mapping.SyncStatus == MappingSynced {
			n++
		}
	}
	return n
}

func countTeamMappings(teams []TeamMapping) int {
	var n int
	for _, mapping := range teams {
		if mapping.SyncStatus == MappingSynced {
			n++
		}
	}
	return n
}
