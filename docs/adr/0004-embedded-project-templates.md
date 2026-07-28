# ADR 0004: Embedded project templates

## Status

Accepted — 2026-07-28

## Context

`foundry init` needs project templates. They could be fetched from a Git
repository at generation time, read from a directory on disk, installed
alongside the binary, or embedded in it.

Remote templates make generation depend on the network and on a repository
staying available and untampered — a supply chain for something as sensitive as
"write these files onto my machine". Templates on disk raise the question of
which copy is authoritative when the binary and the directory disagree.

There is also a safety question. A template engine is a small language. Given
custom functions, filesystem access or shell execution, a template becomes code
that runs on the generating machine.

## Decision

Every template ships inside the Foundry binary via `go:embed`, and is rendered
with `text/template` configured with **no function map** and
`missingkey=error`.

Each stack declares a typed manifest — an explicit inventory of source,
destination, executable bit and selection conditions — rather than the
generator scanning directories. Manifests are versioned and validated on load.

No template is fetched from the network. No plugin system is provided.

## Consequences

- Generation works offline, deterministically, from a single artifact; the
  binary's version fully determines the output.
- Templates cannot read the filesystem, execute processes or call arbitrary
  functions, so a template is data rather than code.
- Every generated file is declared, which is what makes `--dry-run` a genuine
  rehearsal rather than a guess.
- Adding or changing a template requires rebuilding Foundry, and a user cannot
  supply their own template set. That is a deliberate trade for this release;
  user templates will need a design that keeps the safety properties above.
- The binary grows with each template, which at this scale is negligible.
