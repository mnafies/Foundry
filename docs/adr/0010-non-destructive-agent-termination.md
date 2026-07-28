# ADR 0010: Termination preserves history

## Status

Accepted — 2026-07-28

## Context

`foundry org fire` ends an AI engineer's employment. The obvious
implementation deletes the agent file: the agent is gone, the directory is
tidy, and `org list` is clean.

But an organization's history is part of its value. Six months on, the useful
question is rarely "who works here now" — it is "we tried a Gemini QA engineer,
why did we stop?". A deleted file answers nothing. Worse, deletion is
irreversible in a tool that otherwise never destroys user data: every other
Foundry operation preserves or backs up.

There is also a correctness question. A terminated manager's reports would be
left pointing at an agent that no longer exists, and leadership references would
dangle.

## Decision

Termination is a **status transition**, not a deletion. The agent file is
preserved with `status: terminated`, and `terminated` is terminal: an agent
cannot be revived, because rehiring is a new hire with its own record.

Terminated agents release their slug and their capacity, are excluded from
`org list` totals and from `org chart` unless `--include-terminated` is passed.

Firing a manager with active reports is refused unless `--reassign-to` names a
valid active replacement. Reports are moved **before** the manager is
terminated, and organization leadership references are cleared or reassigned in
the same operation.

## Consequences

- The organization's history survives, and `org chart --include-terminated`
  shows what the company used to look like.
- No Foundry command deletes an agent file, so a mistaken `fire` costs a status
  change rather than data.
- The agents directory grows over a project's life. At the documented cap of 200
  active agents this is not a practical problem, and a future prompt can add an
  explicit archive command.
- Slug reuse after termination is allowed, which means two files may share a
  slug across time. They never share an ID, and only one is ever employed.
