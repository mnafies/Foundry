# ADR 0019: A provider run succeeding does not complete, review, or cancel its task

## Status

Accepted — 2026-07-29

## Context

`internal/task` (ADR 0014) already models completion as an explicit,
evidenced human (or human-directed) act: `foundry task complete` requires a
summary and, when review is required, a passed review, and nothing in that
package ever marks a task done as a side effect of anything else. Once
`internal/run` can actually execute a provider and observe its exit code,
the tempting shortcut is obvious: if the process exits zero, why not call
`task complete` automatically and save the operator a step?

Because a zero exit code answers a much narrower question than "is this
task done." It means the provider CLI itself did not crash — not that the
acceptance criteria were met, that the change is correct, that tests
actually ran, or that a reviewer (human or otherwise) has looked at the
diff. A provider can exit zero having written nothing, having written the
wrong thing, or having declared victory prematurely. Treating that exit
code as equivalent to human sign-off would quietly delete the review gate
ADR 0014 built on purpose.

## Decision

A run's outcome and a task's lifecycle are recorded in two separate places
and are never conflated:

- `run.result.status` (`succeeded`, `failed`, `timed_out`, ...) describes
  what the *provider process* did, exactly like `internal/task`'s own
  `Result` describes what a human declared. `foundry run start` and
  `foundry run resume` write this field; they never call into
  `internal/task` to change `task.status` beyond the one narrow exception
  below.
- The task's `status` changes only when an explicit task-lifecycle command
  runs: `foundry task complete` (with its own summary, evidence, and review
  requirements) or `foundry task cancel`. A successful run does not
  complete its task; a failed run does not cancel its task or revert its
  status. Both leave the task exactly where a human left it, with the run's
  evidence available for that human to act on next.

The one status change `run start` does make is moving the task from
`ready`/`assigned` to `in_progress`, and only *after* the provider process
has actually started (never before, and never on `prepare`) — this mirrors
what `foundry task start` already records by hand, just triggered by the
same real-world event (work beginning) instead of a person typing the
command. `run.execution.active_run_id`-style linkage is metadata that says
"this task has an execution in flight," not a claim about whether that
execution succeeded.

Task cancellation, in turn, refuses to cancel a task with a currently active
run unless `--force` is given — cancelling out from under a live process
would abandon it without a record of why, which is the same asymmetry this
ADR exists to prevent in the other direction.

## Consequences

- `foundry run start latest --approve` finishing with `succeeded` is
  informative, not authoritative: the operator (or an assigned reviewer)
  still runs `foundry run evidence` and `foundry task complete --summary
  ...` themselves, on purpose, every time.
- A flaky or wrong provider run can never silently close out a task; at
  worst it leaves a `failed` or `succeeded` run sitting next to a task that
  is still exactly as open as it was before, for a human to evaluate.
- This is consistent with every prior "Foundry proposes, a human decides"
  decision in this codebase (ADR 0012, ADR 0016, ADR 0017): execution is
  the newest capability Foundry has, and it gets the same restraint as
  every capability before it.
