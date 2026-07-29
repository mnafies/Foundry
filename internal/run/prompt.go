package run

import (
	"context"
	"fmt"
	"strings"

	"github.com/mnafies/foundry/internal/goal"
	"github.com/mnafies/foundry/internal/memory"
	"github.com/mnafies/foundry/internal/runtime"
	"github.com/mnafies/foundry/internal/task"
)

// assemblePromptAndContext builds prompt.md (what the provider is told to do)
// and context.md (background briefing) for a newly prepared run. Nothing
// here is sensitive: no tokens, no credentials, no full environment, no
// unrelated memory, no arbitrary files outside the project's own records.
func (s *Service) assemblePromptAndContext(ctx context.Context, rt *runtime.Runtime, t task.Task, run Run, cfg Config) (promptText, contextText string, err error) {
	var deps []task.Task
	for _, id := range t.Dependencies.Requires {
		if d, err := s.tasks.Load(id); err == nil {
			deps = append(deps, d)
		}
	}

	var g goal.Goal
	haveGoal := false
	if t.GoalID != "" {
		if loaded, err := s.goals.Load(t.GoalID); err == nil {
			g = loaded
			haveGoal = true
		}
	}

	promptText = buildPrompt(rt, t, run, deps, g, haveGoal)
	contextText = s.buildContext(rt, t, run, deps, g, haveGoal, cfg)
	return promptText, contextText, nil
}

func buildPrompt(rt *runtime.Runtime, t task.Task, run Run, deps []task.Task, g goal.Goal, haveGoal bool) string {
	var b strings.Builder

	fmt.Fprintf(&b, "# Task Assignment: %s\n\n", t.Title)
	fmt.Fprintf(&b, "Project: %s\n", rt.Project.Name)
	fmt.Fprintf(&b, "Run: %s | Task: %s\n\n", run.ID, t.ID)

	if haveGoal {
		fmt.Fprintf(&b, "## Goal\n\n%s\n\n", g.Title)
	}

	fmt.Fprintf(&b, "## Task Details\n\n")
	fmt.Fprintf(&b, "- ID: %s\n- Type: %s\n- Priority: %s\n- Department: %s\n\n", t.ID, t.Type, t.Priority, t.Department)
	if t.Description != "" {
		fmt.Fprintf(&b, "%s\n\n", t.Description)
	}

	if len(t.AcceptanceCriteria) > 0 {
		fmt.Fprintf(&b, "## Acceptance Criteria\n\n")
		for _, c := range t.AcceptanceCriteria {
			fmt.Fprintf(&b, "- %s\n", c)
		}
		b.WriteString("\n")
	}

	if len(deps) > 0 {
		fmt.Fprintf(&b, "## Dependencies (already completed)\n\n")
		for _, d := range deps {
			fmt.Fprintf(&b, "- %s: %s\n", d.ID, d.Title)
		}
		b.WriteString("\n")
	}

	fmt.Fprintf(&b, "## Review Requirement\n\n")
	if t.Review.Required {
		fmt.Fprintf(&b, "This task requires human review before it can be marked complete. Do not mark it reviewed or approved yourself.\n\n")
	} else {
		fmt.Fprintf(&b, "No formal review is configured, but Foundry still decides completion — you do not mark this task complete.\n\n")
	}

	if run.PlanID != "" {
		fmt.Fprintf(&b, "## Plan\n\nThis run is linked to plan %s.\n\n", run.PlanID)
	}

	fmt.Fprintf(&b, "## Allowed Actions\n\n")
	fmt.Fprintf(&b, "- Work only inside the assigned worktree: %s\n", run.Git.Worktree)
	fmt.Fprintf(&b, "- Read and modify files under this worktree.\n")
	fmt.Fprintf(&b, "- Run relevant tests and linters.\n")
	fmt.Fprintf(&b, "- Commit your own work-in-progress to the run's branch (%s) if that helps you track changes.\n\n", run.Git.Branch)

	fmt.Fprintf(&b, "## Forbidden Actions\n\n")
	b.WriteString("Do not push. Do not merge. Do not deploy. Do not modify .foundry control metadata manually. " +
		"Do not mark the task completed. Work only inside the assigned worktree. Run relevant tests. " +
		"Leave evidence in the repository and process output.\n\n")

	fmt.Fprintf(&b, "## Completion Expectations\n\n")
	b.WriteString("When you believe the work is done, stop and summarize what changed, what you tested, and what remains. " +
		"Foundry — not you — decides whether this task is complete.\n\n")

	fmt.Fprintf(&b, "## Evidence\n\n")
	b.WriteString("Leave your reasoning, test output, and a summary of changes visible in your process output " +
		"and in the files you changed; Foundry will capture git evidence (diff stat, changed files, commits) automatically after this run.\n")

	return b.String()
}

func (s *Service) buildContext(rt *runtime.Runtime, t task.Task, run Run, deps []task.Task, g goal.Goal, haveGoal bool, cfg Config) string {
	var b strings.Builder

	fmt.Fprintf(&b, "# Context Briefing: %s\n\n", t.Title)
	if run.Execution.Attempt > 0 {
		fmt.Fprintf(&b, "This is a resume of a prior attempt (attempt %d). Review the previous result before continuing.\n\n", run.Execution.Attempt+1)
	}

	if cfg.Context.IncludeConstitution && strings.TrimSpace(rt.Constitution) != "" {
		fmt.Fprintf(&b, "## Constitution\n\n%s\n\n", rt.Constitution)
	}

	if cfg.Context.IncludeMemory && rt.Memory != nil {
		if entries, err := rt.Memory.List(memory.Filter{}); err == nil && len(entries) > 0 {
			fmt.Fprintf(&b, "## Relevant Memory\n\n")
			limit := len(entries)
			if limit > 10 {
				limit = 10
			}
			for _, e := range entries[:limit] {
				fmt.Fprintf(&b, "- [%s] %s: %s\n", e.Category, e.Title, e.Content)
			}
			b.WriteString("\n")
		}
	}

	if haveGoal {
		fmt.Fprintf(&b, "## Goal\n\n%s\n\n%s\n\n", g.Title, g.Description)
	}

	if cfg.Context.IncludeTaskDependencies && len(deps) > 0 {
		fmt.Fprintf(&b, "## Dependency Summaries\n\n")
		for _, d := range deps {
			summary := d.Result.Summary
			if summary == "" {
				summary = "(no summary recorded)"
			}
			fmt.Fprintf(&b, "- %s (%s): %s\n", d.ID, d.Title, summary)
		}
		b.WriteString("\n")
	}

	fmt.Fprintf(&b, "## Organization Role\n\n%s (%s)\n\n", run.Agent.Slug, run.Agent.Provider)
	if run.Agent.OrchAgentID != "" {
		fmt.Fprintf(&b, "ORCH agent mapping: %s\n\n", run.Agent.OrchAgentID)
	}

	fmt.Fprintf(&b, "## Git\n\n")
	fmt.Fprintf(&b, "- Base branch: %s\n- Base commit: %s\n- Run branch: %s\n- Worktree: %s\n\n",
		run.Git.BaseBranch, run.Git.BaseCommit, run.Git.Branch, run.Git.Worktree)

	fmt.Fprintf(&b, "## Documents\n\n")
	fmt.Fprintf(&b, "- Prompt: %s\n- Prior result (if any): %s\n", PromptFile, ResultFile)

	return b.String()
}
