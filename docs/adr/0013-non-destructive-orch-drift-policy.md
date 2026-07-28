# ADR 0013: ORCH drift is reported, never resolved automatically

## Status

Accepted — 2026-07-28

## Context

Once agents and teams exist in ORCH, they can be edited or removed there
directly — through `orch agent edit`, `orch team disband`, or by another tool
entirely. Foundry's mappings will then disagree with ORCH's actual state:
missing entities, changed entities, or entities Foundry never created at all.

The tempting shortcut is for `foundry orch sync` to reconcile automatically:
recreate what is missing, update what changed, and prune what Foundry does
not recognise. That last part is the dangerous one — an entity Foundry does
not recognise might be exactly the entity someone deliberately created by
hand, and deleting it because Foundry's map does not have it would destroy
work Foundry never had any right to touch.

## Decision

Drift is classified — `in_sync`, `foundry_changed`, `orch_changed`,
`both_changed`, `missing_in_orch`, or `extra_in_orch` — and reported by
`foundry orch diff`. Nothing is resolved automatically. `sync` recreates a
Foundry entity ORCH lost (`missing_in_orch`) and updates one that changed in
Foundry, but never deletes or modifies an entity ORCH reports that no Foundry
mapping claims. `config.yaml`'s `prune: false` default is absolute in this
release, regardless of what a future flag might offer.

## Consequences

- Nothing Foundry did not create can be destroyed by running a Foundry
  command. That guarantee holds even under drift, even under `--approve`.
- An operator who wants ORCH pruned of entities Foundry does not recognise
  must do it themselves; Foundry will tell them what exists but not remove
  it.
- Drift can accumulate — an `extra_in_orch` entity stays reported forever
  until someone acts on it outside Foundry. That is an accepted cost of never
  guessing at someone else's intent.
- A future release could add an explicit, opt-in prune command with its own
  confirmation ceremony; this ADR does not preclude that, it only refuses to
  make deletion a side effect of the default sync path.
