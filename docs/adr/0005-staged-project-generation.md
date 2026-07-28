# ADR 0005: Staged project generation

## Status

Accepted — 2026-07-28

## Context

Generating a project means writing dozens of files, initializing a repository,
creating a runtime and running a toolchain. Any of those steps can fail: a
template bug, a missing tool, code that does not compile, a full disk.

Writing directly into the destination means a failure leaves a directory that
looks like a project and is not one. That is the worst possible outcome: the
operator has to work out which files are real, and `--force` on a retry then has
to reason about Foundry's own debris.

The destination may also already exist, empty or with the operator's own files
in it.

## Decision

The project is assembled in a staging directory created **beside** the
destination, with `0700` permissions. Templates are rendered, Git is
initialized, the runtime is created and every quality gate — build, vet, tests,
formatting, runtime validation, placeholder scan — runs there.

Only a project that passes every gate is moved:

- destination absent → a single `os.Rename`, so the project appears atomically
- destination present → files merged one at a time, each replaced file backed
  up first to `.foundry/backups/generator/<timestamp>/`

On failure the staging directory is removed and the destination is untouched.
`--force` never deletes a directory and never touches a file Foundry did not
generate.

## Consequences

- A failed generation is a no-op from the operator's point of view.
- "Success" means the project genuinely builds and passes its own tests, so the
  reported outcome is trustworthy.
- Placing staging beside the destination keeps the move on one filesystem; a
  cross-device fallback copies instead.
- Generation costs a build and a test run, making it slower than plain file
  writing. That is the price of the guarantee.
- The parent directory briefly contains a dot-prefixed staging directory, which
  is cleaned up on every path.
