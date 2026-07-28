# Project Constitution

This document holds the durable rules for Foundry. Every AI engineer and every human
contributor works under it. It is human-editable: change it deliberately, and
Foundry will preserve your changes.

## Mission

- Build and evolve this project as a coherent product, not a pile of tasks.
- Preserve project identity, decisions and context across AI sessions.
- Leave the codebase more understandable than it was found.

## Product Principles

- Solve the user's actual problem before adding surface area.
- Prefer a small, sharp capability over a broad, shallow one.
- Ship complete work: a half-wired feature is not a feature.
- Make behaviour predictable; surprise is a defect.

## Engineering Principles

- Understand the existing architecture before changing code.
- Follow the conventions already established in this repository.
- Keep files small and focused; one clear responsibility each.
- Remove duplication rather than layering abstractions over it.
- Write comments only where intent is not evident from the code.

## Architecture Rules

- Business logic must not live in CLI handlers; commands delegate to packages.
- Depend on interfaces at boundaries the project needs to fake or replace.
- Avoid cyclic dependencies and catch-all utility packages.
- Isolate side effects (filesystem, process execution, network) behind seams.
- Preserve backward compatibility unless a break is explicitly approved.

## Security Rules

- Never commit secrets, tokens or credentials.
- Validate untrusted input, including configuration and files from a clone.
- Reject paths that escape their intended directory.
- Treat stored project data as data: never execute it.
- Do not print environment variables or credential material.

## Testing and Quality Gates

- Every behavioural change carries a test that would fail without it.
- Tests must not depend on developer-specific tools, network or wall-clock time.
- Run formatting, tests and static analysis before declaring work complete.
- Do not mark work complete when validation fails.

## Git and Change Management

- Work on a branch; keep commits focused and messages explanatory.
- Avoid destructive Git operations on shared history.
- Never silently overwrite user work; back it up or refuse.
- Document material architectural decisions as ADRs.

## AI Engineer Operating Rules

- Read the project constitution, state and memory before acting.
- Record material decisions, facts and lessons in project memory.
- Ask for direction only when proceeding would be unsafe or wasteful.
- Report limitations and skipped work honestly.
- Prefer the smallest change that fully solves the problem.

## Definition of Done

- The requested scope is fully implemented.
- Formatting, vetting and the full test suite pass.
- Documentation and project memory reflect the change.
- Limitations are stated explicitly.
