# ADR 0003: A human-editable Markdown constitution

## Status

Accepted — 2026-07-28

## Context

Every AI engineer working on a project needs the project's durable rules:
architectural constraints, security requirements, quality gates, and what "done"
means. Those rules could be expressed as structured configuration (YAML lists of
policies), or as a document.

Structured rules are machine-checkable but poor at conveying intent, and they
push operators toward a schema instead of toward writing what they actually
mean. Rules also need to be read by a model, which consumes prose comfortably.

Whatever the format, the file has to survive `runtime init` being run again —
an operator who has spent an hour writing rules must never lose them.

## Decision

The constitution is `.foundry/constitution.md`: a Markdown document Foundry
generates once with sensible generic defaults, then treats as the operator's.

- `runtime init` writes it only when absent, and reports it as *preserved*
  otherwise.
- `runtime init --force` regenerates it, but backs the previous file up to
  `.foundry/backups/<timestamp>/` first.
- `runtime validate` requires it to exist and be non-empty; it does not police
  its structure.
- `resume` condenses it by extracting bullet points, so rules reach a new AI
  session without the surrounding prose.

## Consequences

- Operators write rules in the format that best expresses them, including
  rationale a policy list could not carry.
- The rules land in AI context in a form models read well.
- Foundry cannot mechanically enforce the constitution; it carries and surfaces
  it. Enforcement remains a review and quality-gate concern.
- Bullet extraction is a convention, not a parser: rules written as prose
  paragraphs will not reach the briefing. This is documented rather than
  enforced, so the document stays human-first.
- Because the file is preserved by default, a project can drift from Foundry's
  evolving defaults — an acceptable trade for never destroying operator work.
