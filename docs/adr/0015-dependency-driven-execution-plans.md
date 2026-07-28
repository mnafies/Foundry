# ADR 0015: Execution plans are read-only snapshots, ordered by dependency

## Status

Accepted — 2026-07-28

## Context

Once tasks can depend on each other, be assigned, and require review, a
project needs a way to answer "what can run right now, and in what order?"
without an operator manually tracing the dependency graph by hand. The
tempting shortcut is to make a plan a *live view* — recomputed on the fly
from current task state every time someone asks — which would always be
up to date, at the cost of never being a fixed thing two people (or a human
and an agent) could point at and agree they were looking at the same plan.

The other shortcut is to let a plan mutate tasks directly as it is built —
assigning unassigned work, reordering priorities, or resolving conflicts
itself — which would make "planning" indistinguishable from "acting," and
would violate this prompt's explicit scope: no AI-provider invocation, no
autonomous task modification, planning only.

## Decision

An execution plan (`internal/workplan`) is a persisted, timestamped snapshot:
`foundry plan create` reads the current goal, its tasks, the organization,
and (optionally) ORCH mappings exactly once, computes a dependency-ordered
wave structure, and writes the result to `.foundry/work/plans/`. It never
writes back to a task, a goal, or ORCH. Waves are computed by topological
layering over each task's `dependencies.requires`, with three interchangeable
orderings *within* what the graph already allows a wave to contain
(`dependency-first`, `priority-first`, `balanced`) — dependencies are never
optional to any strategy, only the tie-break differs.

Staleness is a first-class, explicit state rather than something the plan
silently self-heals: each plan stores fingerprints of the goal, task set,
organization, and ORCH mappings it was built from, and `foundry plan show` /
`validate` recompute those fingerprints against current state to report
"stale" — never regenerating in place. An operator who wants an up-to-date
plan runs `plan create` again, deliberately.

## Consequences

- Two commands ten minutes apart against an unchanged project produce
  byte-identical waves — planning is deterministic, which is what makes a
  plan something worth exporting and handing to another system (`plan
  export --format orch`).
- A plan can go stale the moment a task's assignment, status, or dependency
  changes, and it says so rather than quietly drifting from reality; a
  stale-but-structurally-valid plan is reported as "Plan Valid but Stale"
  rather than either a hard failure or a silent pass.
- Nothing about planning can accidentally start work: `plan create` and
  `plan show` are pure reads over goal/task/organization state plus one
  write of the plan file itself. Making a plan happen is still a separate,
  deliberate act from making the work happen.
