# ADR 0012: A stored, fingerprinted plan gates every mutation

## Status

Accepted — 2026-07-28

## Context

Synchronisation creates real ORCH agents and teams. Doing that directly from
`foundry orch sync`, computed fresh each time, means an operator approves a
mutation they have not necessarily seen matched against what actually exists
in ORCH right now — and a plan computed and applied in the same breath cannot
be reviewed by CI, cannot be reasoned about after the fact, and offers no
defense against applying a stale intention if the organization changed
between planning and approving.

ORCH also has a hard structural requirement discovered during inspection:
`orch team create` requires `--lead <agent-id>`, so operations must be applied
in the right order — agents before the teams that depend on them — which is
easier to get right when the whole sequence is planned before anything is
touched.

## Decision

Planning and applying are separate commands. `foundry orch plan` computes a
deterministic set of operations, assigns them a stable sequence, computes a
fingerprint of the organization's desired state, and writes the plan to
`.foundry/integrations/orch/last-plan.yaml`. It mutates nothing else.

`foundry orch sync` requires that stored plan, refuses one containing
unresolved conflicts, refuses one whose fingerprint no longer matches the
organization, refuses one older than 24 hours, and requires an explicit
`--approve` even then. `--dry-run` rehearses the stored plan without applying
it.

The fingerprint is a canonical hash of identities, names, adapters and team
membership — not of timestamps, which change without changing anything a
synchronisation would write.

## Consequences

- A plan can be generated in CI, reviewed by a human or another process, and
  applied later with confidence it still describes the current organization.
- "The organization changed after I planned" is a rejected sync with an
  actionable message, not a mutation based on stale intent.
- Two commands to reach one outcome is more ceremony than a single "sync"
  verb, which is the deliberate cost of the safety.
- The fixed operation ordering (every agent before every team) is a direct,
  tested consequence of ORCH's own `--lead` requirement, not an arbitrary
  Foundry preference.
