# ADR 0009: A data-driven role catalog and one file per agent

## Status

Accepted — 2026-07-28

## Context

Hiring needs to know what a "backend engineer" is: which department, which
provider suits the work, what the position is responsible for, and who may
manage it. That knowledge could live in Go — a switch on the role key inside
the hiring service — or as data the project owns.

Agents themselves could be stored together in one `agents.yaml`, or as one file
each.

A switch on role keys means every new role touches the hiring service, review
logic and output code, and a project cannot add a role of its own without a
Foundry release. A single agents file means every hire rewrites the whole
roster, two concurrent changes conflict over unrelated agents, and a diff shows
noise rather than the change.

## Decision

Roles are a **typed catalog**, generated into `roles.yaml` and read from there.
The hiring service never switches on a role key: it looks the role up, inherits
its department, provider recommendation, responsibilities and capabilities, and
applies its `allowed_managers` rules generically. The catalog validates itself —
every allowed manager must be a real role that actually manages agents.

Each agent is **one file**, named from its ID and slug at hire time. The name
never changes, so renaming rewrites one file rather than creating a duplicate.

## Consequences

- Adding a role is a data change; a project can extend its own catalog without
  a Foundry release, and the built-in catalog is regenerated only under
  `--force`.
- One hire touches one new file: diffs are readable, and unrelated agents never
  conflict.
- Role-specific behaviour cannot hide in the code, because there is nowhere to
  put it.
- Cross-file references (agent → role → department) must be validated
  explicitly, which is why `org validate` exists and is thorough.
- A project that edits `roles.yaml` into something invalid is refused at
  validation rather than silently half-working — including during `org init`,
  which validates what it leaves behind.
