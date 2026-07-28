# ADR 0006: Generated projects carry a Foundry runtime

## Status

Accepted — 2026-07-28

## Context

A generated project should be ready for AI-assisted development immediately,
not after someone remembers to run `foundry runtime init`. That means it needs
project identity, state, operating rules, context and memory from its first
commit.

Two questions followed. Should the generator write `.foundry` files itself,
since it knows more about the project than the runtime engine does? And what
should happen with `--no-git`, given that the runtime anchors a project to a
repository?

Writing runtime files in the generator would duplicate the schema, the
validation and the atomic-write behaviour in a second place, and the two copies
would drift.

## Decision

Generated projects always carry a Foundry runtime, created by calling the
existing `runtime.Init` engine inside the staging directory. The generator then
customizes only what it uniquely knows: the real project name, the selected
provider and orchestrator, an inception-phase state with a concrete goal, a
starting context document, and stack-specific constitution rules. Initial
decisions and facts are written through the memory engine, never as raw YAML,
and only for choices actually made.

`provider: auto` is preserved as `auto` rather than resolved to whatever is
installed on the generating machine.

`--no-git` is refused with an explanatory error, and documented as reserved for
a future release.

## Consequences

- A generated project answers `foundry status`, `foundry runtime validate` and
  `foundry resume --format markdown` from the moment it exists.
- There is exactly one implementation of the runtime schema; the generator
  cannot drift from it, and generated projects are validated by the same engine
  as existing ones.
- Projects stay portable: the runtime does not encode the generating machine's
  installed tools.
- Foundry cannot generate a project outside a Git repository. That is a real
  limitation, accepted because the alternative — a project that fails its own
  validation — is worse than an honest refusal.
- Runtime schema changes will apply to generated projects automatically, which
  is the point, but it does mean generator tests depend on runtime behaviour.
