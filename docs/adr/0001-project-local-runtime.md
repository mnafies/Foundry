# ADR 0001: Project-local runtime in `.foundry`

## Status

Accepted — 2026-07-28

## Context

Foundry must preserve project identity, decisions, state and operating context
across AI sessions that share no memory. That state has to live somewhere.

Three options were considered:

1. A user-global store (`~/.foundry/projects/<id>`), keyed by path.
2. A project-local directory committed with the repository.
3. A remote service.

A global store detaches project truth from the code it describes: a clone on
another machine, or a teammate's checkout, starts blind. A remote service adds
network, auth and availability concerns that a v0.1 runtime does not need, and
would make Foundry unusable offline.

The directory name also matters. Other tools generate `.ai/` and `.orchestry/`,
and future Foundry releases may generate those *for* them.

## Decision

Foundry stores runtime data in a project-local `.foundry/` directory at the
repository root, discovered by walking upward for a `.git` marker. Foundry
refuses to initialize outside a repository.

State, constitution, context and memory are version-controlled by default; only
`runs/`, `locks/` and `backups/` are git-ignored.

## Consequences

- A clone carries the project's identity, rules and memory with it; a new AI
  session on any machine is oriented by the repository itself.
- Project truth is reviewable: changes to state or rules show up in diffs and
  pull requests like any other change.
- Foundry works offline and needs no account.
- The runtime is anchored to Git. Non-Git projects are unsupported for now.
- `.foundry` stays Foundry's namespace; generating `.ai/` or `.orchestry/` for
  other tools remains possible without conflict.
- Anything genuinely secret must never be written to the runtime, because the
  runtime is intended to be committed.
