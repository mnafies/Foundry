# Controlled Provider Execution

Controlled execution turns a ready task into an actual invocation of an AI
provider CLI (Claude Code, Codex, Gemini) — inside its own isolated Git
worktree, under an explicit human approval gate, with the outcome captured
as evidence. It lives beside the rest of the runtime, in
`.foundry/runs/`, and is an optional extension: a project without it works
exactly as before. See ADR 0016 for why this did not exist before this
release, and ADR 0017–0019 for why it works the way it does.

```text
.foundry/runs/
├── config.yaml              # approval, git, execution, context and evidence policy
├── index.yaml                # derived accelerator, rebuilt from runs/ on every write
├── locks/
│   └── .gitkeep
├── runs/
│   └── run_<id>/
│       ├── run.yaml          # the run's own record: status, git, execution, approval, result
│       ├── prompt.md          # what the provider is told to do
│       ├── context.md         # background briefing for the provider (or a resumed session)
│       ├── stdout.log         # captured provider stdout
│       ├── stderr.log         # captured provider stderr
│       ├── events.jsonl       # append-only lifecycle event log
│       ├── evidence.yaml      # git diff/commits, exit code, test claims, notes
│       ├── result.yaml        # structured outcome, written whenever a run finishes
│       └── snapshots/         # reserved for future point-in-time captures
└── worktrees/
    └── run_<id>/              # the run's isolated Git worktree (created by "run prepare")
```

Controlled execution initializes itself the first time `foundry run
prepare` runs in a project (`internal/run.Repository.Ensure`); there is no
separate `foundry run init` command. A generated project (via
`internal/generator`) gets this scaffold — `config.yaml`, an empty
`index.yaml`, and the three subdirectories — for free, with no run ever
pre-created.

## Command tree

```text
foundry run
├── prepare   validate a task and assemble an isolated worktree, branch, and prompt
├── start     invoke the provider (requires --approve; foreground in v0.1)
├── status    show a run's current lifecycle status
├── list      list runs
├── show      show one run in full
├── logs      show captured stdout/stderr
├── stop      end a running or starting run
├── resume    retry a stopped or failed run in its same worktree (requires --approve)
├── evidence  capture or show a run's git/exit-code/test evidence
├── validate  check one run, or the whole store, for consistency
└── cleanup   remove a finished run's worktree (requires --approve)
```

Every argument that names a run accepts either its ID or the literal string
`"latest"`.

## Run model and lifecycle

A run (`internal/run.Run`) moves through twelve statuses, and every
transition is enforced centrally (`run.CanTransition`), never scattered
across command handlers:

```text
prepared → approved → starting → running → stopping → stopped
running → succeeded | failed | timed_out
stopping → succeeded | failed | timed_out   (the process may finish before the grace period elapses)
stopped | failed | timed_out → approved     (via "run resume")
prepared | approved → cancelled
* → invalid                                  (via "run validate", never a lifecycle command)
stopped | failed | timed_out | succeeded | cancelled | invalid → cleaned
```

`Status.Active()` (prepared through stopping) is what "one active run per
task" and the configured concurrency limit both count against; `Terminal()`
(succeeded, failed, timed_out, cancelled, invalid, cleaned) is everything
past that no further lifecycle command — other than cleanup — can move.

A run records: which agent and provider it is attributed to
(`agent.id/slug/provider`, plus a read-only `agent.orch_agent_id` when ORCH
integration maps that agent); its Git isolation (`git.base_branch`,
`git.branch`, `git.worktree`, `git.base_commit`, `git.head_commit`); its
execution state (provider, adapter, the exact command array, PID, start/
finish times, exit code, timeout, stop-requested time, attempt number); its
approval state (who prepared it, whether/when start and resume were
approved); and its result (status, summary, changed files, commits, tests,
warnings, errors).

## Approval model

See ADR 0017. `run start`, `run resume`, and `run cleanup` each require
`--approve`, gated by `config.yaml`'s `approval` section
(`require_start_approval`, `require_resume_approval`,
`require_cleanup_approval` — all default `true`). `run prepare` requires no
approval because it never invokes a provider or changes the task; it is the
proposal, not the act.

## Worktree isolation

See ADR 0018. `run prepare` creates a dedicated branch and worktree in one
atomic `git worktree add -b <branch> <path> <base>`, under
`config.yaml`'s `git.worktree_root` (default
`.foundry/runs/worktrees`) and named `<git.branch_prefix>/<run-id>`
(default prefix `foundry/run`). `git.require_clean_main_worktree` (default
`true`) refuses to prepare a run while the project's own working tree has
uncommitted changes, so a run's isolation is never undermined by mixing in
whatever the operator was already midway through.

`git.auto_commit`, `git.auto_push`, and `git.auto_merge` all default to,
and are meant to stay, `false` — Foundry never performs any of the three on
a run's behalf, regardless of the run's outcome.

## Provider adapters

`internal/runner` is deliberately a separate package from the pre-existing
`internal/provider` (detection-only, used by `doctor`): a `Runner` actually
starts a process that can write to a worktree, which is a materially
different responsibility from asking "is this CLI installed."

```go
type Runner interface {
    ID() string
    Inspect(ctx context.Context) (Capabilities, error)
    BuildCommand(spec ExecutionSpec) (Command, error)
    Start(ctx context.Context, spec ExecutionSpec, io ExecutionIO) (Process, error)
}
```

`ExecutionSpec` carries the prompt text, an absolute working directory, a
timeout, and an already-allowlisted `Env []string` — a Runner never sees the
caller's full process environment and never stores or inspects a
credential. `Command` exposes the concrete argument array an adapter would
run (inspectable and unit-testable without starting anything), and every
adapter passes its prompt as a single argument, never through shell
interpolation.

Three real adapters are registered by default (`runner.Default`):
`claude` (Claude Code), `codex`, and `gemini`. A fourth, `shell`, exists for
local/test use and is disabled unless a project's `config.yaml` explicitly
sets `execution.allow_shell_provider: true`.

**Known limitation — unverified command shapes.** None of `claude`, `codex`,
or `gemini` was installed on the machine this was built on, so the exact
non-interactive invocation of each was not confirmed against a real binary,
despite that being the preferred approach. The command shapes implemented,
based on each CLI's documented behaviour, are:

| Provider | Command |
| --- | --- |
| Claude Code | `claude -p <prompt> --output-format text` |
| Codex | `codex exec <prompt>` |
| Gemini | `gemini -p <prompt>` |

Each adapter's `Inspect` also currently assumes any installed binary
supports non-interactive execution (`SupportsNonInteractive: true`) rather
than actually probing for it — the same caveat. Before relying on this in a
project with these CLIs installed, run `claude --help`, `codex --help`, and
`gemini --help` and adjust `internal/runner/{claude,codex,gemini}.go` and
`internal/runner/shared.go`'s `inspectBinary` to match. Every adapter's
tests use `runner.Fake` instead of a real binary, so this correction does
not require rewriting any test.

## Process supervision

`internal/runner`'s `process_unix.go` and `process_windows.go` isolate the
one part of this that is not portable. On Unix, a started process leads its
own process group (`Setpgid: true`), and termination signals the whole
group (`syscall.Kill(-pid, ...)`) so a provider's own child processes are
reached too. `SIGTERM` first, then `SIGKILL` after a configurable grace
period (`config.yaml`'s `execution.stop_grace_period`, default 10s).

Windows has no equivalent to `SIGTERM` through `os/exec`; `terminate` and
`forceKill` both fall back to `cmd.Process.Kill()` on that platform, so
grace periods are not honoured there in this release — a documented
limitation, not a silent gap.

A run's timeout (`config.yaml`'s `execution.default_timeout`, default 30
minutes, overridable per run) is enforced by a `context.WithTimeout` wrapped
around the process; `run start` distinguishes a timeout
(`run.status = timed_out`) from an ordinary non-zero exit
(`run.status = failed`) and from a manual stop (`run.status = stopped`) —
three different outcomes that get recorded, and remembered, differently.

## Foreground execution (v0.1)

`foundry run start` blocks until the provider process exits, times out, or
is stopped — this release does not implement detached background
supervision, because none could be guaranteed reliably cross-platform in
the time available, and pretending to background a process that is not
backgrounded would be worse than not offering it. The `--foreground` flag
exists for forward compatibility (it is accepted and defaults to `true`);
passing `--foreground=false` produces a warning rather than silently
behaving as if it worked. This is the direction ADR 0017 and this document
both call out as the recommended next scope.

`run stop`, run from a separate terminal while a `run start` blocks in
another, works by reading the PID `run start` recorded on `run.yaml` and
signalling it directly — the two commands coordinate through the run's own
lock and its persisted state, not through any shared in-process handle.

## Evidence

`foundry run evidence` captures, from the run's worktree: the base commit,
current HEAD, changed files (`git diff --name-only` plus untracked/modified
paths from `git status`), a diff stat, and the commit log since the base.
It also records the provider's exit code and the paths to its captured
logs. `--add-test <name-or-command>` records that string as a claim the
operator is making about what they ran — it is never executed by Foundry;
`internal/run`'s tests specifically assert this (`TestEvidenceAddTestNeverExecutesIt`).
`--refresh` recomputes the Git-derived fields against the worktree's current
state; without it, evidence is additive (new tests/notes accumulate; Git
fields are captured once and kept).

## Result persistence

`result.yaml` is written every time a run reaches succeeded, failed,
timed_out, or stopped (and would be for cancelled, once something actually
cancels a run — no code path does yet). It is a structured, standalone
snapshot (status, attempt, provider, exit code, start/finish times, and the
same `Result` fields embedded in `run.yaml`) — reading it alone answers "how
did this run end" without needing `run.yaml` too. `foundry run validate`
reports its absence on an older run as an informational compatibility note,
never a failure: a run written before this existed, or by an older Foundry
version, remains fully valid and readable.

`foundry run resume` snapshots the attempt that just ended — its
`result.yaml`, `stdout.log`, and `stderr.log` — into `snapshots/` before
resetting the run for another attempt, so retrying a run never silently
discards what a previous attempt produced.

## Task integration

A run and its task are linked by ID (`run.task_id`), never merged into one
file: `internal/task` continues to know nothing about `internal/run` (an
import in that direction would be a package cycle, since `internal/run`
already depends on `internal/task` for validation). `foundry task show`
queries the run store separately, at the CLI layer, and displays a task's
latest and (if any) active run — an absent or unreadable run store degrades
that display to nothing extra, never an error, since execution is optional.

`run start` moves its task from `ready`/`assigned` to `in_progress` only
after the provider process has actually started; a run finishing —
successfully or not — never changes the task's status further (ADR 0019).
`foundry task cancel` refuses to cancel a task with a currently active run
unless `--force` is given.

## Plan integration

`foundry run prepare --plan <id-or-latest>` is optional, never required.
When given, it resolves the plan (rejecting one that is stale, per
`workplan.Service.Stale`) and warns — without failing — if the task is not
actually part of that plan's waves. The resolved plan's ID and goal ID are
recorded on the run for traceability; no plan validation blocks a run that
was never meant to go through one.

## ORCH integration

Read-only, exactly like `internal/resume`'s existing ORCH section: if an
agent has a synced ORCH mapping, its ORCH agent ID is recorded on the run
(`agent.orch_agent_id`) as metadata. Nothing in `internal/run` creates an
ORCH task, calls `orch task`, or lets ORCH launch a provider independently —
Foundry's own approval gate is the only path to actually starting one.

## Status and resume integration

`foundry status` gains an "Execution" section (`internal/status.Execution`):
initialized/healthy, total/prepared/running/succeeded/failed counts, and
the latest run's ID and status — following the exact optional-extension
pattern `Organization`, `Orch`, and `Work` already use (absence is a state,
not a fault; an unreadable run store degrades readiness and says why).
`foundry resume --format markdown|terminal|json` gains a matching
"Execution" section listing prepared runs awaiting approval and
stopped/failed runs awaiting a resume decision, each with a one-line
recommended next action — never full logs, only enough to point a session
at `foundry run show <id>` for the rest.

## Security controls

- The provider subprocess always inherits this process's full environment
  (`os.Environ()`) — exactly what it would see if an operator ran the
  provider CLI directly in their own shell. Foundry does not maintain a list
  of every provider's auth variable name to forward selectively; the
  provider authenticates itself, the same way it would outside Foundry
  entirely.
- Foundry itself never stores or inspects a credential value. What IS
  bounded is what Foundry *writes about* the environment: `config.yaml`'s
  `execution.capture_environment_allowlist` (default `PATH`, `HOME`,
  `GOPATH`, `GOMODCACHE`) names which environment variable **keys** —
  never values — may be recorded as evidence metadata
  (`run.execution.environment_keys`, `evidence.yaml`'s
  `environment_keys`). This list must only ever contain safe, non-secret
  variable names; it has no effect on what the subprocess itself receives.
- Every adapter passes its prompt as a single command-line argument; nothing
  in `internal/runner` builds a command through shell string
  concatenation.
- `stdout.log`/`stderr.log` are capped (`config.yaml`'s
  `execution.maximum_log_bytes`, default 10MB) by a wrapping writer that
  drops further bytes rather than growing the file without bound.
- `events.jsonl` is append-only, schema-versioned, and tolerates a malformed
  trailing partial line without panicking (`ReadEvents` skips any line that
  fails to parse).
- Worktree paths are always resolved through `storage.SafeJoin` against the
  project root, rejecting a path that would escape it.
- A run never falls back to a different provider than the one it resolved
  during `prepare` — if that provider becomes unavailable by the time
  `start` re-validates it, the run fails rather than silently substituting
  another.

## No-auto-merge policy

Restated because it is the constraint every other decision above serves:
`internal/run` contains no code path that runs `git push`, `git merge`, or
any GitHub/GitLab API call, under any run outcome, at any point in its
lifecycle. `config.yaml`'s `git.auto_commit`, `git.auto_push`, and
`git.auto_merge` exist as visible, permanently-false-by-default fields
specifically so a future change to enable any of them is a deliberate,
reviewable edit to a project's own configuration — never a Foundry
default that changed underneath it.
