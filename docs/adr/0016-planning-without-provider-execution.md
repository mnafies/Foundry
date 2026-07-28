# ADR 0016: Planning stops at the plan — no provider or ORCH execution yet

## Status

Accepted — 2026-07-28

## Context

With goals, tasks, dependencies, assignments, and execution plans in place,
the natural next question is "why not just run it?" — take a ready task,
invoke its assigned agent's provider, and mark it complete when the provider
finishes. The infrastructure to *describe* an assignment (agent, provider
preference, ORCH mapping) already exists on every task, which makes the gap
to *acting on* that description look small.

It is not small. Actually invoking a provider means process execution,
timeouts, output capture, retry policy, cost and token accounting, and a
decision about what "done" means when a provider disagrees with its own
acceptance criteria — an entire operational surface this prompt's scope
explicitly excludes: no AI-provider invocation, no ORCH task creation or
execution, no autonomous coding, no worktrees, no retries, no schedulers, no
background workers. Building any part of that surface now, even a minimal
version, would mean guessing at requirements Prompt #007 and later are meant
to define deliberately.

## Decision

Every command this prompt adds — `goal`, `task`, and `plan` in full,
including lifecycle transitions, review workflow, and dependency
management — only ever reads and writes Foundry's own YAML records. Nothing
in `internal/goal`, `internal/task`, or `internal/workplan` shells out to a
provider binary, calls the ORCH CLI to create or run anything, or spawns a
process on a task's behalf. `foundry task start` records that work has
begun; it does not begin any work itself. `foundry plan export --format
orch` produces a portable specification another system could consume; it
does not call `orch task create` to hand that specification over.

The one integration point that does reach outside `.foundry/work/` is
read-only: plan building may read ORCH's existing agent/team mappings
(`internal/orchsync`'s `Repository.LoadMappings`) to annotate a plan with
execution routing information, exactly the way `foundry resume` already
reads them for its briefing. Reading that mapping is inspection, not
execution, and is symmetric with every other optional-extension pattern in
the codebase (an absent organization, an absent ORCH integration, and now an
absent work store all degrade to "not initialized" rather than an error).

## Consequences

- A project can build a complete plan of ordered, assigned, review-gated
  work and still have made zero calls to Claude Code, Codex, Gemini, or
  ORCH — planning has no side effects outside `.foundry/work/`.
- The execution-mapping surface (actually running a task, retrying a failed
  one, tracking token cost, opening a pull request) is deferred whole to
  Prompt #007, with this prompt's task and plan records as its input rather
  than a partially-built version of its own.
- `foundry task complete` still requires a human (or an agent acting through
  the CLI, not through Foundry orchestrating it) to say a task is done and
  supply evidence — completion is asserted, not verified by Foundry running
  anything. That remains true until a later prompt decides otherwise.
