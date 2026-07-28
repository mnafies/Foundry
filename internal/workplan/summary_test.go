package workplan

import (
	"context"
	"os"
	"testing"

	"github.com/mnafies/foundry/internal/task"
	"github.com/mnafies/foundry/internal/work"
)

// TestFiveSinglyAssignedTasksSummary is the exact SecureLens regression: five
// tasks, each with exactly one assignee, must summarize and render as five
// assigned tasks — not ten. Before the fix, RenderTerminal added
// countAssignedInWaves(p) on top of the already-correct Summary.Assigned,
// double-counting every task once from the summary and once from its wave
// placement.
func TestFiveSinglyAssignedTasksSummary(t *testing.T) {
	root := testProject(t)
	fixture := withOrg(t, root)
	g := withGoal(t, root, "Build SecureLens MVP")
	taskSvc := newTaskService(root)

	titles := []string{
		"Define SecureLens MVP product scope",
		"Design repository scanning architecture",
		"Implement repository scanning API",
		"Test repository scanning API",
		"Review repository scanning implementation",
	}
	for _, title := range titles {
		taskSvc.Create(task.CreateOptions{
			Title: title, Goal: g.ID, NoReview: true, Assignees: []string{fixture.Backend.ID},
		})
	}

	planSvc := newPlanService(root)
	p, err := planSvc.Create(context.Background(), CreateOptions{Goal: g.ID})
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}

	if p.Summary.TotalTasks != 5 {
		t.Errorf("TotalTasks = %d, want 5", p.Summary.TotalTasks)
	}
	if p.Summary.Assigned != 5 {
		t.Errorf("Assigned = %d, want 5", p.Summary.Assigned)
	}
	if p.Summary.Unassigned != 0 {
		t.Errorf("Unassigned = %d, want 0", p.Summary.Unassigned)
	}

	rendered := RenderTerminal(p, "Build SecureLens MVP", AgentNames{})
	if !containsLine(rendered, "5 Assigned") {
		t.Errorf("rendered output does not contain \"5 Assigned\":\n%s", rendered)
	}
	if containsLine(rendered, "10 Assigned") {
		t.Errorf("rendered output double-counts assignments:\n%s", rendered)
	}
}

// TestMultiAssigneeTaskDoesNotInflateAssignedCount confirms Assigned counts
// tasks, not assignment relationships: a task with two assignees still
// counts once toward Assigned and Unassigned stays accurate. The
// relationship count is available separately as TaskAgentAssignments.
func TestMultiAssigneeTaskDoesNotInflateAssignedCount(t *testing.T) {
	root := testProject(t)
	fixture := withOrg(t, root)
	g := withGoal(t, root, "Goal")
	taskSvc := newTaskService(root)

	taskSvc.Create(task.CreateOptions{
		Title: "Pair task", Goal: g.ID, NoReview: true,
		Assignees: []string{fixture.Backend.ID, fixture.QA.ID},
	})
	taskSvc.Create(task.CreateOptions{Title: "Solo task", Goal: g.ID, NoReview: true, Assignees: []string{fixture.Reviewer.ID}})

	planSvc := newPlanService(root)
	p, err := planSvc.Create(context.Background(), CreateOptions{Goal: g.ID})
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}

	if p.Summary.TotalTasks != 2 {
		t.Fatalf("TotalTasks = %d, want 2", p.Summary.TotalTasks)
	}
	if p.Summary.Assigned != 2 {
		t.Errorf("Assigned = %d, want 2 (tasks, not relationships)", p.Summary.Assigned)
	}
	if p.Summary.TaskAgentAssignments != 3 {
		t.Errorf("TaskAgentAssignments = %d, want 3 (2 + 1 relationships)", p.Summary.TaskAgentAssignments)
	}
}

// TestReviewerDoesNotInflateAssignmentCount confirms a reviewer is never
// treated as an assignee: a reviewed, unassigned task still counts as
// unassigned.
func TestReviewerDoesNotInflateAssignmentCount(t *testing.T) {
	root := testProject(t)
	fixture := withOrg(t, root)
	g := withGoal(t, root, "Goal")
	taskSvc := newTaskService(root)

	taskSvc.Create(task.CreateOptions{Title: "Reviewed but unassigned", Goal: g.ID, Reviewer: fixture.Reviewer.ID})

	planSvc := newPlanService(root)
	p, err := planSvc.Create(context.Background(), CreateOptions{Goal: g.ID, IncludeBlocked: boolPtr(true)})
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}

	if p.Summary.Assigned != 0 {
		t.Errorf("Assigned = %d, want 0: a reviewer is not an assignee", p.Summary.Assigned)
	}
	if p.Summary.Unassigned != 1 {
		t.Errorf("Unassigned = %d, want 1", p.Summary.Unassigned)
	}
	if p.Summary.TaskAgentAssignments != 0 {
		t.Errorf("TaskAgentAssignments = %d, want 0", p.Summary.TaskAgentAssignments)
	}
}

// TestWaveCreationDoesNotDuplicateAssignments builds a multi-wave plan (so
// tasks are actually distributed across more than one wave, exactly like the
// real SecureLens plan) and confirms the summary still matches the number of
// distinct assigned tasks, not the number of wave-task placements summed
// across every wave.
func TestWaveCreationDoesNotDuplicateAssignments(t *testing.T) {
	root := testProject(t)
	fixture := withOrg(t, root)
	g := withGoal(t, root, "Goal")
	taskSvc := newTaskService(root)

	first, _ := taskSvc.Create(task.CreateOptions{
		Title: "First", Goal: g.ID, NoReview: true, Assignees: []string{fixture.Backend.ID},
	})
	taskSvc.Create(task.CreateOptions{
		Title: "Second", Goal: g.ID, NoReview: true, Assignees: []string{fixture.QA.ID},
		DependsOn: []string{first.Task.ID},
	})
	taskSvc.Create(task.CreateOptions{
		Title: "Third", Goal: g.ID, NoReview: true, Assignees: []string{fixture.Reviewer.ID},
		DependsOn: []string{first.Task.ID},
	})

	planSvc := newPlanService(root)
	p, err := planSvc.Create(context.Background(), CreateOptions{Goal: g.ID})
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	if len(p.Waves) < 2 {
		t.Fatalf("waves = %d, want at least 2 so this actually exercises multi-wave placement", len(p.Waves))
	}

	// Count how many (task, agent) placements exist across every wave, the
	// way the old, buggy renderer effectively did.
	var placementsAcrossWaves int
	for _, wave := range p.Waves {
		for _, wt := range wave.Tasks {
			if len(wt.AssignedAgents) > 0 {
				placementsAcrossWaves++
			}
		}
	}
	if placementsAcrossWaves != 3 {
		t.Fatalf("precondition: placements across waves = %d, want 3 (one per task)", placementsAcrossWaves)
	}
	if p.Summary.Assigned != 3 {
		t.Errorf("Assigned = %d, want 3", p.Summary.Assigned)
	}

	rendered := RenderTerminal(p, "Goal", AgentNames{})
	if !containsLine(rendered, "3 Assigned") {
		t.Errorf("rendered output does not contain \"3 Assigned\":\n%s", rendered)
	}
}

// TestExistingPlanSchemaVersion1RemainsReadable decodes a plan file shaped
// exactly like one written before TaskAgentAssignments existed — the new
// field is simply absent from the YAML, not present-and-zero. It must load
// without error, and the absent field must decode as the zero value rather
// than invalidate the file.
func TestExistingPlanSchemaVersion1RemainsReadable(t *testing.T) {
	root := testProject(t)
	planSvc := newPlanService(root)

	legacyYAML := `
version: 1
id: pln_legacy
name: Legacy Plan
goal_id: gol_legacy
status: ready
strategy: dependency-first
created_at: 2026-01-01T00:00:00Z
updated_at: 2026-01-01T00:00:00Z
source:
  goal_fingerprint: abc
  task_fingerprint: def
  organization_fingerprint: ghi
  orch_mapping_fingerprint: jkl
summary:
  total_tasks: 2
  ready: 0
  blocked: 0
  assigned: 2
  unassigned: 0
  review_tasks: 0
  estimated_parallel_groups: 1
waves:
  - number: 1
    tasks:
      - task_id: tsk_a
        title: A
        assigned_agents: [agt_a]
        reason: No incomplete dependencies
warnings: []
conflicts: []
`
	if _, err := planSvc.Repository().Ensure(); err != nil {
		t.Fatalf("Ensure() error = %v", err)
	}
	path, err := work.RecordPath(work.NewLayout(root).PlansPath(), "pln_legacy")
	if err != nil {
		t.Fatalf("resolving legacy plan path: %v", err)
	}
	if err := os.WriteFile(path, []byte(legacyYAML), 0o644); err != nil {
		t.Fatalf("writing legacy plan file: %v", err)
	}

	loaded, err := planSvc.Repository().Load("pln_legacy")
	if err != nil {
		t.Fatalf("Load() error = %v, want the pre-existing schema version 1 file to remain readable", err)
	}
	if loaded.Summary.TotalTasks != 2 || loaded.Summary.Assigned != 2 {
		t.Errorf("summary = %+v, want the legacy fields preserved", loaded.Summary)
	}
	if loaded.Summary.TaskAgentAssignments != 0 {
		t.Errorf("TaskAgentAssignments = %d, want 0 (absent from the legacy file, not invalidating it)", loaded.Summary.TaskAgentAssignments)
	}
}

func containsLine(text, want string) bool {
	for _, line := range splitLines(text) {
		if line == want {
			return true
		}
	}
	return false
}

func splitLines(text string) []string {
	var lines []string
	start := 0
	for i, r := range text {
		if r == '\n' {
			lines = append(lines, text[start:i])
			start = i + 1
		}
	}
	lines = append(lines, text[start:])
	return lines
}

func boolPtr(b bool) *bool { return &b }
