# ADR 0017: Explicit human approval before any provider process starts

## Status

Accepted — 2026-07-29

## Context

`internal/run` closes the gap ADR 0016 deliberately left open: Foundry can
now actually invoke a provider CLI (Claude Code, Codex, Gemini) against a
task, inside its own isolated worktree. That is the single biggest increase
in blast radius this codebase has taken on — every prior command only ever
read and wrote Foundry's own YAML records; a provider process can read and
write arbitrary files, run arbitrary local commands (tests, linters, build
tools), and take an unbounded amount of wall-clock time.

The prompt that authorized this work was explicit and repeated: Foundry must
never merge, push, open a pull request, deploy, or mark a task complete
without an explicit command, and the operator must always be able to see
what would run before it runs. A design where `foundry run prepare` and
`foundry run start` are the same command — or where `start` runs
automatically once a run is prepared — would make the single riskiest
action in the whole system the easiest one to trigger by accident.

## Decision

Preparing a run and starting a run are two separate, non-optional steps:

- `foundry run prepare <task>` validates the task, its dependencies, its
  assignee, and the resolved provider's availability; creates an isolated
  Git worktree and branch; and assembles `prompt.md` and `context.md`. It
  never invokes a provider and never changes the task's own status.
- `foundry run start <run> --approve` is the only command that starts a
  provider process, and it refuses to run without the `--approve` flag —
  there is no configuration flag, environment variable, or default that
  makes this optional. The same gate applies to `foundry run resume
  --approve` (restarting a stopped or failed run) and `foundry run cleanup
  --approve` (removing a worktree), because both are also one-way
  operations on real Git state.

Approval is per-invocation, not per-project: approving one run does not
approve the next one. `config.yaml`'s `approval` section
(`require_start_approval`, `require_resume_approval`,
`require_cleanup_approval`) exists so a project can see and audit its own
policy, not so it can be silently disabled — every default is `true`, and
turning one off is a deliberate, visible edit an operator makes to their own
repository, not a Foundry decision.

## Consequences

- An operator can always inspect a prepared run (`run show`, `run
  validate`) — including the exact prompt a provider would receive — before
  anything executes.
- Automating "prepare and immediately start" is still possible for a team
  that wants it, by scripting both commands together with `--approve`
  supplied explicitly; the point is that no one gets there by omission.
- This is the same shape as ADR 0012's plan-before-mutation and ADR 0016's
  planning-without-execution decisions: Foundry keeps proposing and
  deciding as distinct steps, all the way down to the process level.
