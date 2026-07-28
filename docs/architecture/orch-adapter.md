# ORCH Adapter

Foundry drives ORCH as an execution backend. The Foundry organization is
authoritative; ORCH holds the execution structure — teams and agents — that
the organization implies. Synchronisation runs one way: **Foundry → ORCH**.
Changes made inside ORCH are reported as drift and never imported, because two
sources of truth is none.

This integration establishes structure and detection only. It does not run
tasks, invoke providers, or make autonomous code changes — that is later
scope.

## Directory

```text
.foundry/integrations/orch/
├── config.yaml          # typed, human-editable integration configuration
├── state.yaml            # lifecycle status, last plan/sync ids, drift summary
├── mappings.yaml          # the durable link between Foundry and ORCH identities
├── last-plan.yaml         # the most recent synchronization proposal
├── last-sync.yaml         # the most recent synchronization result
├── snapshots/<ts>-<id>/   # a record of state immediately before each sync
└── locks/                 # the exclusive synchronization lock
```

ORCH's own workspace, `.orchestry/`, is untouched by Foundry except through
`orch init` when no workspace exists yet. It is never Foundry's source of
truth and Foundry never reads it directly — only through the ORCH CLI.

## Verified against ORCH 1.0.31

Every command and flag this adapter uses was checked against the installed
binary, not assumed from documentation:

```text
orch --version                              → 1.0.31
orch --help                                 → team, agent, goal, task, status, init, ...
orch agent add --help                       → --adapter claude, opencode, codex, cursor,
                                                pi, grok, antigravity, shell
orch team create --help                     → --lead <agent-id> is REQUIRED
orch agent list --json / team list --json   → real JSON shapes below
```

Two facts drove the design:

1. **`orch agent add --help` fails with "Not initialized" before a workspace
   exists** — including its help text. So capability detection treats that
   failure as data ("no workspace yet"), not an error.
2. **`orch team create` requires `--lead <agent-id>`.** ORCH has no concept of
   an empty team. This is why the plan always sequences every agent before
   the teams that contain them, and why a department with no agent capable of
   leading cannot be synchronised.

ORCH also accepts `--adapter gemini` without complaint — it does not validate
the adapter name against its own advertised list. That is exactly why Foundry
checks a Foundry provider's adapter against `orch agent add --help`'s own
output rather than trusting the exit code: a silently accepted adapter that
cannot run is worse than a refusal.

## Adapter interface

```go
type Adapter interface {
    Inspect(ctx, root) (Capabilities, error)
    Initialize(ctx, root, InitSpec) (InitResult, error)
    ListTeams(ctx, root) ([]RemoteTeam, error)
    ListAgents(ctx, root) ([]RemoteAgent, error)
    CreateAgent(ctx, root, AgentSpec) (RemoteAgent, error)
    CreateTeam(ctx, root, TeamSpec) (RemoteTeam, error)
    JoinTeam(ctx, root, teamID, agentID) error
    DisableAgent(ctx, root, agentID) error
}
```

There is deliberately no `UpdateAgent`: ORCH offers none, so a changed agent
is re-created and the stale one is left in ORCH rather than deleted — nothing
Foundry did not create is ever removed. There is no `DeleteTeam` or
`DeleteAgent` at all.

`internal/orch.CLI` is the concrete implementation: every call is an argument
array through the Foundry executor, run in the project directory (ORCH
resolves its workspace from the working directory and offers no directory
flag). `internal/orchsync` depends only on the interface, so a second
orchestrator can be added without touching the synchronisation domain, and
tests use `fakeAdapter`, an in-memory ORCH that behaves like the real one —
including refusing a team with no lead.

## Capability detection

`Inspect` never mutates: it asks `--version`, `--help`, and
`agent add --help`, and derives:

- whether the binary answers at all,
- the version,
- which top-level commands exist (`team`, `agent`, `goal`, `task`, ...),
- which provider adapters `agent add` advertises,
- whether an ORCH workspace already exists in this project.

Capabilities are cached per `Service` instance — one inspection per command
invocation — and never assumed from a version string alone.

## Team mapping

Foundry department → ORCH team, with rules:

- Only **active departments with at least one active agent** become teams.
  An empty department is org-chart decoration, not execution structure.
- The team's lead is the department's own manager, when one exists and holds
  a role that manages agents; otherwise the first agent in deterministic
  order. ORCH requires a lead — there is no way to create a team without one.
- ORCH's teams are flat. Foundry's department hierarchy (Executive → Product,
  Architecture, Engineering → Security/QA/DevOps) is not mirrored as nested
  ORCH teams; each department that qualifies becomes one flat ORCH team, and
  the department's mission is carried into the team description.

## Agent mapping

Foundry active agent → ORCH agent. Only active agents are created.

- **Terminated** agents: mapping preserved, never recreated. If the mapped
  ORCH agent still exists, it is disabled rather than deleted.
- **Inactive/suspended** agents: reported as skipped, never created. ORCH's
  `agent disable` only applies to an agent that already exists in ORCH; an
  agent that was never synchronised has nothing to disable.
- What is carried into the ORCH agent's role text: mission, role, department,
  reporting line, responsibilities, capabilities, and working rules (tests
  required, review required, direct-main-changes allowed). Nothing that could
  identify a credential.
- Every synchronised agent is created with `--approval-policy manual`: this
  release synchronises an organization, it does not authorise unattended
  work.

## Provider adapter mapping

| Foundry provider | ORCH adapter | Verified |
| --- | --- | --- |
| `claude` | `claude` | yes |
| `codex` | `codex` | yes |
| `shell` | `shell` | yes |
| `gemini` | *(no ORCH adapter)* | confirmed absent from `agent add --help` |

An agent whose provider has no ORCH adapter is a **plan conflict**, with
guidance pointing at `foundry org update <agent> --provider <supported>`. It
is never silently substituted.

## Plan model

`foundry orch plan` builds a deterministic set of operations by comparing:
the organization's desired state, the stored mappings, and ORCH's actual
teams and agents. It mutates nothing except the stored plan itself — safe to
run from CI at any time.

Operation types: `create_team`, `update_team`, `preserve_team`,
`create_agent`, `update_agent`, `disable_agent`, `preserve_agent`,
`skip_agent`, `conflict`.

Ordering is fixed: every agent operation precedes every team operation,
because ORCH cannot create a team without an already-existing lead agent.
Within that, agents and departments are walked in the project's own
deterministic order (`agent.Sort`, declared department order), so the same
organization always produces the same plan, byte for byte in its fingerprint.

## Synchronisation safety

`foundry orch sync` refuses to run unless, in order:

1. a stored plan exists,
2. it has no unresolved conflicts,
3. its **fingerprint** still matches the organization's current desired
   state (a canonical hash of identities, names, adapters, and team
   membership — deliberately excluding timestamps),
4. it is not older than 24 hours,
5. the Git working tree is clean (configurable, on by default),
6. `--approve` is present (or `--dry-run`, which applies nothing regardless).

`--dry-run` reports what would happen and touches neither the filesystem
state nor ORCH. Applying only ever creates or disables — the config's
`prune: false` default is absolute in this release: nothing is ever deleted
from ORCH, and nothing Foundry did not create is ever touched.

## Locking

A file-based lock (`.foundry/integrations/orch/locks/sync.lock`) serialises
synchronisation across processes — an in-memory mutex would not survive two
separate `foundry` invocations. It records the operation ID, PID, hostname and
acquisition time. A lock is only reclaimed when its process is verifiably gone
**and** it is older than 30 minutes; a live process's lock is never taken. The
lock is released on both the success and the failure path.

## Snapshots

Immediately before a real synchronisation, the current mappings, integration
state, and ORCH's observed teams/agents are written to
`.foundry/integrations/orch/snapshots/<timestamp>-<sync-id>/`. This is
diagnostic material for understanding what happened, not an automatic
rollback — restoring from a snapshot is a decision a human makes later.

## Drift policy

`foundry orch diff` classifies drift as `in_sync`, `foundry_changed`,
`orch_changed`, `both_changed`, `missing_in_orch`, or reports entities
`extra_in_orch`. It is **read-only** and resolves nothing: an ORCH-side
change is reported, never imported; an entity Foundry did not create is
reported as extra and left alone. The only path from drift to a fixed state
is a human running `foundry orch plan` and then deliberately `sync --approve`.

## Status and resume integration

Both treat the integration as an **optional extension**: absent means
"not initialized" (a state, not a fault) and never invalidates the Foundry
runtime or organization. A corrupt integration is a fault: status degrades
and reports it, and resume refuses to summarise a team it cannot verify.

## Security boundaries

- No provider credentials are read, stored, or printed.
- No environment variables are dumped.
- Every ORCH invocation is an argument array through the Foundry executor —
  never a shell string, never interpolated.
- ORCH output is parsed as untrusted data, size-bounded, and never executed.
- No task or provider is ever invoked; `execution.allow_*` stay `false` and
  validation refuses an integration that claims otherwise.
- Paths (the workspace directory, integration files, agent references) are
  checked with `storage.SafeJoin`; nothing escapes `.foundry/integrations/orch`.
- No destructive pruning, ever, regardless of configuration in this release.

## Future task and goal integration

ORCH exposes `goal` and `task` commands today; Foundry deliberately does not
use them yet. `foundry orch status` reports them as "available but unused" so
their existence is visible without implying Foundry acts on them. Wiring them
in — task assignment, goal tracking, provider execution — is later scope,
once the organization and execution structure this prompt establishes has
proven itself.
