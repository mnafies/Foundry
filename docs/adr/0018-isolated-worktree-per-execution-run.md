# ADR 0018: One Git worktree and branch per execution run

## Status

Accepted — 2026-07-29

## Context

A provider process invoked by `foundry run start` can edit, create, and
delete files without further human confirmation of each change. Running it
directly against the project's main working tree would mean a failed or
misbehaving run corrupts the operator's own in-progress work, and that two
runs prepared back to back (or a run and a human editing at the same time)
would step on each other's uncommitted changes with no way to tell whose
edit is whose.

The alternative of running providers inside ephemeral containers or VMs was
considered and rejected for this release: it adds a real infrastructure
dependency (a container runtime, image management, volume mounts) for a
project type — a local Git repository a developer already has cloned —
where Git itself already has a mechanism built for exactly this problem.

## Decision

`foundry run prepare` creates a dedicated Git worktree and branch for every
run, in one atomic operation (`git worktree add -b <branch> <path>
<base>`), rooted under `.foundry/runs/worktrees/run_<id>/` and named
`<branch_prefix>/run_<id>` by default. The base branch and the base commit
it resolved to are recorded on the run (`git.base_branch`,
`git.base_commit`), so evidence and validation can always answer "isolated
from what, exactly."

A provider process only ever receives that worktree's absolute path as its
working directory — never the project's own root — so nothing it does can
touch the operator's main checkout, and nothing it does is visible to
another run's worktree.

Foundry never commits, pushes, or merges on a run's behalf (`auto_commit`,
`auto_push`, and `auto_merge` in `config.yaml` all default to, and are
expected to stay, `false`); a provider may commit its own work-in-progress
to the run's branch if that helps it track changes, but moving that work
anywhere else — onto the base branch, to a remote, into a pull request — is
always a separate, explicit human action outside Foundry's run engine
entirely.

`foundry run cleanup` removes a finished run's worktree, but only after
confirming (via `git log <base>..<branch>`) that the branch carries no
commits the operator hasn't already dealt with — and even then, only with
`--force` if it does. Cleanup never deletes the branch by default, and never
deletes `run.yaml`, its logs, or its evidence: the worktree is disposable,
the record of what happened in it is not.

## Consequences

- Two runs — for the same task after a retry, or for two different
  tasks — never share a working directory, so their file changes cannot
  collide.
- A run's isolation is inspectable after the fact: `run show` and `run
  evidence` both report exactly which branch, base commit, and worktree
  path were used, independent of whether that worktree still exists.
- This is a real limitation, not a full sandbox: a provider process still
  runs with the same OS user, filesystem permissions (outside its worktree),
  and network access as the Foundry process itself. Worktree isolation
  bounds *which files* a run can accidentally corrupt on a shared branch; it
  is not a security boundary against a deliberately malicious provider
  binary. `execution.allow_network` and the environment allowlist
  (`execution.capture_environment_allowlist`) are the only additional
  controls this release provides, and both are documented as such in
  `docs/architecture/controlled-execution.md`.
