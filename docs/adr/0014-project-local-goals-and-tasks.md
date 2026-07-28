# ADR 0014: Goals and tasks are project-local records, not ORCH's

## Status

Accepted — 2026-07-28

## Context

Foundry needed a way to represent strategic goals and the tasks that serve
them: what to build, who is doing it, what it depends on, and what proves it
is done. ORCH itself ships `goal` and `task` commands (`internal/orch`'s
capability detection already records `Goals`/`Tasks` as things ORCH can do),
so the tempting shortcut was to drive those directly and let ORCH be the
source of truth for work management, the same way it will eventually execute
work.

That shortcut has the same problem the AI organization prompt already solved
for agents and departments: Foundry's model of "what work exists" would only
be as good as whatever ORCH happens to expose today, on whatever schedule
ORCH's own release cadence dictates, in whatever shape ORCH's own goal/task
commands choose. A project's task history would live somewhere Foundry does
not control and cannot guarantee is even present — `foundry status` already
treats ORCH as optional, and work management needed to work identically
whether or not ORCH, or any provider, is installed at all.

## Decision

Goals (`internal/goal`) and tasks (`internal/task`) are Foundry-owned,
project-local records under `.foundry/work/goals/` and `.foundry/work/tasks/`
— one YAML file per record, plus a derived index, following exactly the
shape `internal/organization` already established for agents. They are
schema-versioned, validated on every read, and never require ORCH,
a provider, or a network connection to create, update, or query.

ORCH's own `goal`/`task` commands are deliberately unused. Foundry's goals
and tasks are a planning and bookkeeping layer that exists independently of
whatever executes the work; a later integration may map a Foundry task onto
an ORCH run, but the task's identity, lifecycle, and history live in
`.foundry/work/`, not in ORCH.

## Consequences

- A project can create, assign, and track goals and tasks with zero external
  dependencies — the same guarantee `foundry org` already gives for the AI
  organization.
- Foundry's task history survives an ORCH reinstall, an ORCH version change,
  or a project that never installs ORCH at all.
- A future execution-mapping integration (Prompt #007 and later) has to
  build a translation layer from Foundry tasks to ORCH runs, rather than
  getting one for free — an accepted cost, in exchange for not coupling
  Foundry's planning model to a backend it does not control.
