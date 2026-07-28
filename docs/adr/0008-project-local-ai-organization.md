# ADR 0008: Project-local AI organization

## Status

Accepted — 2026-07-28

## Context

Foundry manages AI engineers. Until now it knew which providers were installed
on a machine, but nothing about who works on a project: what they are for, what
they may decide, or who they answer to. Every session started as if it were the
only engineer in the company.

Where should that organization live? A user-global registry
(`~/.foundry/organizations/`) would let one team definition serve many projects,
but it detaches the organization from the code it works on: a clone on another
machine, or a teammate's checkout, would see nothing. A remote service adds
network, auth and availability concerns to an offline-first tool.

There is also a compatibility question. Thousands of `.foundry` directories at
schema version 1 already exist without an organization, and they must keep
working.

## Decision

The organization is project-local, in `.foundry/organization/`, and is an
**optional extension of schema version 1** rather than a new schema version.

- `runtime validate` does not require it; a project without one is valid.
- `status` reports an absent organization as "not initialized", never as a
  fault. A *corrupt* one is a fault.
- `resume` describes the organization when present and says so plainly when
  absent.
- The organization records its `project_id` and validation refuses a mismatch,
  so a copied directory cannot silently attribute work to the wrong project.

## Consequences

- A clone carries its team definition with it; a new AI session on any machine
  learns who else works here from the repository itself.
- The organization is reviewable: hires and reporting changes appear in diffs
  like any other change.
- Existing projects keep working untouched, and adopting an organization is one
  command.
- One organization cannot yet be shared across several projects. That is a real
  limitation, accepted because a shared registry would give up the property
  that makes this useful — the team travels with the code.
- Organization data is committed, so nothing secret may ever be written to it.
