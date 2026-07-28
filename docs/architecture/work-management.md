# Work Management: Goals, Tasks, and Execution Plans

Work management turns a project's strategic goals into ordered, assigned,
dependency-tracked tasks — and produces deterministic execution plans over
them. It lives beside the rest of the runtime, in `.foundry/work/`, and is an
optional extension: a project without it works exactly as before.

```text
.foundry/work/
├── config.yaml           # policy defaults, limits, and planning behaviour
├── goals/
│   └── gol_<id>.yaml     # one file per goal
├── tasks/
│   └── tsk_<id>.yaml     # one file per task
├── plans/
│   └── pln_<id>.yaml     # one file per execution plan
└── indexes/
    ├── goals.yaml        # derived accelerator, rebuilt from goals/ on every write
    ├── tasks.yaml        # derived accelerator, rebuilt from tasks/ on every write
    └── plans.yaml        # derived accelerator, rebuilt from plans/ on every write
```

Work management initializes itself the first time `foundry goal create` or
`foundry task create` runs in a project — there is no separate
`foundry work init` command. `internal/work` owns this shared plumbing
(paths, config, lazy initialization); it knows nothing about goals, tasks or
plans themselves, which live in their own packages.

## Goal model

A goal (`internal/goal`) is a strategic outcome: `internal/organization`'s
role and department catalog answers "who can do work," a goal answers "what
outcome is the work for." Fields include a title, description, priority
(`low`/`medium`/`high`/`critical`), an owner (a human by default, or an
agent), a timeframe (milestone, sprint, optional target date), success
criteria, and labels.

Lifecycle:

```text
draft → active → paused → active
active → achieved
active → cancelled
achieved → archived
cancelled → archived
```

Closing a goal as `achieved` normally requires every non-cancelled task to be
completed; `--force` overrides that and records the unfinished count as a
warning rather than silently ignoring it. Cancelling never requires that.

## Task model

A task (`internal/task`) is an actionable unit of work, optionally linked to
a goal by ID. It carries a type (`product`, `architecture`, `feature`,
`bug`, `security`, `testing`, `devops`, `documentation`, `research`,
`review`, `maintenance`, `release`), a priority, an optional department,
zero or more assignees, required dependencies, acceptance criteria, a review
policy, execution metadata (estimated complexity, risk, provider preference,
parallelizability), and — once complete — a result (summary, evidence,
who completed it).

Lifecycle:

```text
draft → ready → assigned → in_progress → blocked → in_progress
in_progress → in_review → in_progress
in_review → completed
in_progress → completed   (only when review is not required)
ready|assigned|in_progress|blocked → cancelled
completed|cancelled → archived
```

Every transition is enforced centrally (`task.CanTransition`), never
scattered across command handlers.

### Dependency graph

A task's file stores only what it *requires*; the reverse relationship
(`blocks` — which tasks are waiting on this one) is always derived at read
time from every other task's `requires`, never trusted as stored data. This
is what keeps the graph from drifting: there is exactly one place a
dependency edge is written, and one place it is read back from in both
directions.

Readiness (`task.Readiness`) walks a task's requirements and classifies each
one explicitly:

- **Completed** dependency → satisfies the requirement.
- **Archived** dependency → satisfies it only if it was completed before
  being archived; an archived-but-never-completed task does not.
- **Cancelled** dependency → never satisfies it, and says so by name, rather
  than being silently indistinguishable from "not started yet."

Cycle detection (`task.DetectCycle`) and graph rendering (`task.BuildGraph`)
are both bounded by the task count, so a corrupt or adversarial file cannot
make either hang.

## Assignment and review

Assigning an agent to a task (`Service.Assign`) checks the agent exists and
is active, checks per-agent active-task capacity
(`limits.maximum_active_tasks_per_agent`, default 3), and warns — never
blocks — when the agent's role does not match the task type's recommended
role (`task.RecommendedRole`). Assigning a `ready` task moves it to
`assigned`; the reverse (`Unassign`) returns an empty task to `ready` and
refuses to strip the last assignee from an `in_progress` task without
`--force`.

Review is a distinct, optional policy per task (`Review.Required`), not a
side effect of assignment. `foundry task review request` moves a task into
`in_review`; `approve` records a reviewer, timestamp and summary but leaves
the task `in_review` until an explicit `foundry task complete`; `reject`
returns it to `in_progress` with the concern recorded. A task's sole
implementer cannot also act as its reviewer — review is enforced as a
separate act from doing the work, not a checkbox the same agent ticks twice.

## Execution plans

An execution plan (`internal/workplan`) is documented in full in
[ADR 0015](../adr/0015-dependency-driven-execution-plans.md): a persisted,
timestamped snapshot of one goal's ready-to-run tasks, ordered into
dependency-respecting waves. `foundry plan create --goal <goal>` is the only
thing that produces one; nothing else mutates a plan file after it exists.

### Scope and strategy

By default a plan excludes completed, cancelled, and archived tasks always,
and blocked tasks unless `--include-blocked` is passed; unassigned tasks are
included by default (`--include-unassigned=false` to exclude them). Three
strategies pick the order *within* what the dependency graph leaves free —
dependencies are mandatory under all three:

- **dependency-first** — deterministic tie-break (title) only.
- **priority-first** — higher-priority tasks first within a wave.
- **balanced** — tasks whose assignee already carries less load from this
  same plan go first, so one agent's tasks are not all front-loaded into
  the earliest wave they could possibly occupy.

### Conflicts vs. warnings

A plan with any **conflict** reports `status: invalid` and its waves are
left empty rather than half-computed over a graph known to be broken:
dependency cycles, a dependency referencing a task that no longer exists, an
assignee that no longer resolves to an active agent, per-agent capacity
exceeded, a task requiring review with no reviewer, a reviewer who is also
the sole implementer, an unsupported provider preference, or (with
`--require-orch`) a missing ORCH integration or agent mapping.

**Warnings** never block readiness: a role/task-type mismatch, a department
with no active agent, or a goal target date already passed with tasks still
outstanding.

### Fingerprints and staleness

Every plan stores four fingerprints — goal, task set, organization, and
ORCH mappings — computed as a deterministic hash over the fields that matter
(status, priority, assignment, dependencies; not timestamps alone, since a
frozen or coarse clock must not mask a real content change). `foundry plan
show` and `foundry plan validate` recompute these against current state and
report staleness explicitly; neither ever regenerates a plan in place. `plan
validate` exits non-zero for a structurally invalid plan, and non-zero for a
stale one too unless `--allow-stale` is passed — "Plan Valid but Stale" is a
distinct, real outcome from either full validity or a hard failure.

### Export

`foundry plan export` renders a plan as `markdown` (a human execution
briefing), `json` or `yaml` (the plan's own structured shape), or `orch` (a
portable work-item specification with each task's Foundry-to-ORCH agent
mapping, when one exists). Every format is pure rendering over already-built
plan data; producing the `orch` format never calls ORCH, per
[ADR 0016](../adr/0016-planning-without-provider-execution.md). Writing to
`--output <path>` refuses to overwrite an existing file without `--force`.

## Security

Every goal, task, and plan ID doubles as its file name
(`work.RecordPath`), resolved through the same `storage.SafeJoin` boundary
`internal/organization` uses for agent files — a hand-edited or malformed ID
cannot escape its directory. Symlinked record files are refused outright.
String and list fields are bounded centrally (title, description, success
criteria, acceptance criteria, evidence, labels, dependencies, assignees),
so a runaway agent or a hostile hand-edit cannot turn a task file into an
unbounded log. Malformed YAML is reported as a validation finding, never a
panic.

## Integration with status, resume, memory, and generation

`foundry status` and `foundry resume` both gain a Work section
(`status.Work`, `resume.Work`) that summarises active goals, in-flight
tasks, and the latest plan — following exactly the optional-extension
pattern `Organization` and `Orch` already established: absent work
management is a state, not a fault; a work store that exists but cannot be
read is reported as invalid. Once work management exists, it becomes the
authoritative source for `state.yaml`'s task-count summary rather than a
second, independently-maintained copy.

Durable memory is recorded for goal creation and closure, task blocking, and
task completion — never for `list`, `show`, `validate`, or an ordinary
assignment, which would turn memory into a log rather than a set of things
worth remembering later.

Generated projects (`foundry init`) receive the `.foundry/work/` scaffold
with no goals or tasks pre-created — `ROADMAP.md` explains how to create the
first one, rather than Foundry inventing placeholder work on a project
owner's behalf.

## What this does not do

Per [ADR 0016](../adr/0016-planning-without-provider-execution.md), none of
this invokes an AI provider, creates or runs anything in ORCH, opens a
worktree, retries a failed task, tracks token cost, or opens a pull request.
A task's `execution.provider_preference` and a plan's ORCH agent mapping are
routing information for a future execution layer to consume — recorded now,
acted on later.
