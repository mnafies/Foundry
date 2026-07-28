# ADR 0011: Foundry is authoritative over ORCH

## Status

Accepted — 2026-07-28

## Context

Foundry now models a persistent AI organization and needs to project it onto
ORCH, the execution backend that actually runs agents and teams. Two systems
holding the same information need a rule for which one wins when they
disagree, or every command becomes a negotiation.

The alternative — a bidirectional sync where either side's edits flow to the
other — sounds convenient until an agent edited directly in ORCH silently
overwrites an agent hired through `foundry org hire`, or vice versa. At that
point neither system is authoritative and both are unreliable.

## Decision

Foundry's organization is the single source of truth. Synchronisation is
one-way: **Foundry → ORCH**. `foundry orch sync` creates and updates ORCH
entities to match the organization; it never reads an ORCH-side edit back
into `.foundry`. Differences discovered on the ORCH side are surfaced by
`foundry orch diff` as drift, for a human to act on, and are never imported
automatically.

This is recorded as project memory at initialization time, not only in code,
because it is a decision every future contributor — human or AI — needs to
know before touching either side.

## Consequences

- An operator always knows where to make an organizational change: in
  Foundry. ORCH-side edits are visible as drift but do not silently persist
  past the next sync.
- ORCH remains free to be operated directly for anything outside Foundry's
  model (goals, tasks, direct agent tweaks); those simply are not
  synchronised back and Foundry does not need to understand them.
- A future ORCH-to-Foundry import is not precluded by this decision, but it
  is out of scope here and would need its own conflict-resolution design.
- The organization is, once again, the thing worth backing up and reviewing;
  ORCH's state is reconstructable from it.
