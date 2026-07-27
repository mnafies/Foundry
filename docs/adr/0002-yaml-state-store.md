# ADR 0002: YAML files as the v0.1 state store

## Status

Accepted — 2026-07-28

## Context

The runtime needs to persist project metadata, state and memory. The obvious
candidates are an embedded database (SQLite, BoltDB), JSON files, or YAML files.

The data is small, human-scale and changes at human speed. Its primary readers
are an AI engineer assembling context and a human reviewing what changed. It
must survive merges between teammates, and it is committed to Git (ADR 0001).

A database gives transactions and queries Foundry does not yet need, and it
gives up the two properties that matter most right now: readable diffs and
hand-editability. JSON has neither comments nor comfortable multi-line strings —
awkward for a constitution-adjacent document set.

## Decision

YAML files under `.foundry/` are the source of truth for the v0.1 runtime. Every
structured file carries `version: 1` (see ADR 0003 for the constitution, which
is Markdown).

All reads and writes go through `internal/storage`, which:

- decodes and encodes typed documents,
- writes atomically (temp file in the destination directory, fsync, rename),
- distinguishes not-found, malformed and I/O errors,
- enforces a 4 MiB document cap,
- refuses configured paths that escape `.foundry`.

No package outside `internal/storage` calls `os.WriteFile`.

## Consequences

- Project state is diffable, reviewable and mergeable; a bad change is visible
  in code review.
- Operators can fix a broken runtime with an editor.
- Every write is crash-safe: a failed write leaves the previous file intact.
- Concurrent writers are not coordinated. `locks/` exists for when runs need it.
- Queries are linear scans. Fine at this scale; a future task index may need
  something else.
- A malformed hand edit is possible, so validation is a first-class feature
  (`foundry runtime validate`) rather than an afterthought.
