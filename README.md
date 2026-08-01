# Foundry

AI Software Company Operating System.

Foundry sits above AI providers and orchestration engines. It manages AI
engineers — Claude Code, Codex, Gemini and ORCH — and preserves project
identity, decisions, state and operating context across sessions that share no
memory of their own.

```text
Founder → Foundry → AI Company Runtime → ORCH / Claude Code / Codex / Gemini → Software Projects
```

## Install

```bash
go build -o foundry .
```

## Web UI

Foundry juga memiliki operational web UI untuk mengelola runtime project yang
sama melalui Docker Compose:

```sh
docker compose up -d --build
```

Lalu buka `http://localhost:8080`.

Lihat [docs/web-ui-user-guide.md](docs/web-ui-user-guide.md).

## Commands

### Create a project

```sh
foundry init SecureLens
foundry init SecureLens --module github.com/mnafies/securelens --description "Unified security scanner aggregation platform"
foundry init SecureLens --dry-run          # plan it, write nothing
foundry init SecureLens --deployment none  # no Dockerfile or Compose file
foundry init Notes --stack blank --deployment none
```

Generates a complete project: application code, tests, documentation, AI
operating rules, development tooling, a Git repository on `main`, and a Foundry
runtime — then proves it works. The project is assembled in a staging directory
and only moved into place once it builds, vets clean, passes its own tests and
validates its runtime. A failed generation leaves nothing behind.

| Flag | Default | Meaning |
| --- | --- | --- |
| `--directory` | `./<project-name>` | where to create the project |
| `--module` | `example.com/<slug>` | Go module path |
| `--description` | a generic line | one-line product description |
| `--stack` | `go-api` | `go-api` or `blank` |
| `--deployment` | `docker-compose` | `docker-compose` or `none` |
| `--provider` | `auto` | `auto`, `claude`, `codex`, `gemini` or `none` |
| `--orchestrator` | `orch` | `orch` or `none` |
| `--non-interactive` | off | fail rather than ask anything |
| `--dry-run` | off | plan the generation without writing |
| `--force` | off | generate into a non-empty directory, backing up replaced files |
| `--no-git` | off | reserved for a future release; currently refused |
| `--json` | off | emit JSON instead of human-readable output |

`--force` never deletes anything: it replaces only Foundry-generated files, and
copies every file it replaces to `.foundry/backups/generator/<timestamp>/`.
Files Foundry did not generate are left untouched.

The `blank` stack generates documentation, `.foundry/` state and AI rules with
no application code — it requires `--deployment none`.

See [docs/architecture/project-generator.md](docs/architecture/project-generator.md).

### Manage the AI organization

```sh
foundry org init                              # found the organization
foundry org hire backend --provider codex     # hire an AI engineer
foundry org hire reviewer --provider claude
foundry org list                              # who works here
foundry org show backend-engineer             # one engineer in full
foundry org update backend-engineer --reports-to <agent>
foundry org chart                             # the reporting hierarchy
foundry org fire backend-engineer --reason "scope changed"
foundry org validate                          # check it is consistent
```

Every project can employ an AI engineering organization: eight departments, a
catalog of thirteen roles, and one file per hired agent under
`.foundry/organization/`. It is an optional extension — a project without one
works exactly as before.

**Providers.** `auto` (the default) prefers the role's recommendation, falls
back to any installed AI provider, and — when none is installed — records the
recommendation and hires the agent `inactive` with an explanation. An explicit
`--provider` that is not installed is refused unless you pass
`--allow-unavailable`. The agent file always stores a concrete provider, so a
project behaves the same on a teammate's machine.

**Reporting.** A manager must exist, be active, hold a role that manages agents,
and be permitted by the report's role. Self-reporting and cycles are refused on
write and detected on read.

**Lifecycle.** `active`, `inactive`, `suspended`, `terminated`. `fire`
transitions an agent to terminated and **keeps its file** — history is part of
an organization's value. A manager with active reports cannot be fired until
they are reassigned with `--reassign-to`.

**Generated projects** get an organization by default; `foundry init
--no-organization` skips it, and `foundry org init` can be run later.

All org commands support `--json`.

See [docs/architecture/ai-organization.md](docs/architecture/ai-organization.md).

### Manage the ORCH execution backend

```sh
foundry orch init                # wire ORCH into this project
foundry orch plan                # see what synchronizing would do
foundry orch sync --approve      # apply the plan
foundry orch diff                # show drift between Foundry and ORCH
foundry orch status               # summarize the integration
foundry orch validate             # check it is consistent
foundry orch agents                # Foundry agent → ORCH agent mapping
foundry orch teams                 # Foundry department → ORCH team mapping
```

Foundry manages ORCH as an execution backend; the AI organization is
authoritative. Synchronization runs one way, **Foundry → ORCH**: changes made
directly in ORCH are reported as drift by `foundry orch diff` and are never
imported back into `.foundry`.

**Planning is separate from applying.** `plan` computes a deterministic set of
operations and stores them; nothing is written to ORCH until `sync --approve`.
A plan whose fingerprint no longer matches the organization, or that is more
than 24 hours old, is refused — re-plan instead. `sync --dry-run` rehearses
without touching ORCH.

**Provider mapping** (verified against ORCH 1.0.31): `claude`, `codex` and
`shell` map to ORCH adapters of the same name. `gemini` has no ORCH adapter —
an agent on Gemini is reported as a plan conflict with guidance to reassign
it, never silently substituted.

**Nothing is ever deleted.** Terminated agents are disabled in ORCH, not
removed; entities ORCH holds that Foundry did not create are reported and left
alone. This release establishes structure only — it does not run tasks or
invoke providers.

Generated projects skip ORCH by default; pass `--with-orch` to `foundry init`
to wire it in (and `--orch-allow-unavailable` if ORCH is not installed yet).

All orch commands support `--json`.

See [docs/architecture/orch-adapter.md](docs/architecture/orch-adapter.md).

### Manage goals, tasks, and execution plans

```sh
foundry goal create \
  --title "Build SecureLens MVP" \
  --priority high

foundry task create \
  --goal build-securelens-mvp \
  --title "Define product scope" \
  --type product

foundry task assign define-product-scope \
  --agent chief-technology-officer

foundry task dependency add implement-scanner \
  --depends-on define-product-scope

foundry plan create \
  --goal build-securelens-mvp
```

```sh
foundry goal list | show | update | close | validate
foundry task list | show | update | assign | unassign | start | block | unblock | complete | cancel | validate
foundry task dependency add | remove | list | graph | validate
foundry task review request | approve | reject
foundry plan show latest | list | validate latest | export latest --format markdown|json|yaml|orch
```

Goals and tasks live in `.foundry/work/` and initialize themselves on the
first `goal create` or `task create` — there is no separate init command.
A task's required dependencies must be completed (or a previously-completed
task that was later archived) before it can start; a cancelled dependency
never satisfies one. Assignment checks the agent is active and under its
configured active-task capacity; review is a distinct, optional policy per
task, and a task's sole implementer cannot also approve its own review.

An execution plan is a deterministic, dependency-ordered snapshot of one
goal's ready tasks, built once and never mutated in place — re-plan with
`plan create` to pick up changes. `plan validate` distinguishes structurally
invalid, valid-but-stale, and fully valid, and exits accordingly unless
`--allow-stale` is passed. None of this invokes a provider or touches ORCH;
`plan export --format orch` produces a portable specification without
calling ORCH itself.

All goal, task, and plan commands support `--json`.

See [docs/architecture/work-management.md](docs/architecture/work-management.md).

### Run a task under controlled execution

```sh
foundry run prepare define-securelens-mvp-product-scope
foundry run show latest
foundry run start latest --approve
foundry run status latest
foundry run logs latest --tail 100
foundry run evidence latest
foundry run validate latest
```

```sh
foundry run status | list | show | logs | stop | resume | evidence | validate | cleanup
```

`run prepare` validates the task, its dependencies, its assignee, and the
resolved provider's availability, then creates an isolated Git worktree and
branch and assembles `prompt.md`/`context.md` — it never invokes a provider
and never changes the task's own status. `run start` is the only command
that actually invokes a provider, and it refuses to run without
`--approve`; v0.1 runs it in the foreground only, so the command blocks
until the provider exits, times out, or `run stop` (run from another
terminal) ends it. A run finishing — even successfully — never merges,
pushes, opens a pull request, deploys, or completes its task on its own:
that remains an explicit `foundry task complete` (or `run resume`, or `run
cleanup --approve`) away.

All run commands support `--json`.

See [docs/architecture/controlled-execution.md](docs/architecture/controlled-execution.md).

### Inspect the machine

```bash
foundry doctor
```

Detects the toolchain Foundry depends on (Git, Go, Docker, ORCH) and the AI
engineers available to be put to work (Claude Code, Codex, Gemini). A missing
tool is a finding, not a failure: `doctor` exits zero unless it hits an
unexpected internal error.

### Create the project runtime

```bash
foundry runtime init            # create .foundry/ in this repository
foundry runtime init --force    # regenerate defaults, backing up what it replaces
```

Creates `.foundry/` in the repository containing the working directory. It is
idempotent and never overwrites files you have edited; `--force` regenerates
Foundry-managed defaults and backs up every non-empty file it replaces to
`.foundry/backups/<timestamp>/`. The project ID and creation time survive both.

Refuses to run outside a Git repository.

### Check the runtime

```bash
foundry runtime validate
```

Validates schema versions, required files, configured paths, project identity,
state counts and memory integrity. Exits non-zero when the runtime is invalid.

### See where the project stands

```bash
foundry status
foundry status --json
```

Loads the runtime and reports identity, state, task counts, runtime health and
the engines available on this machine. A degraded environment is reported, not
hidden. `--json` emits a stable schema with no decoration.

### Record durable memory

```bash
foundry memory add decision \
  --title "Use YAML for v0.1 state" \
  --content "Project-local YAML is the source of truth for the v0.1 runtime." \
  --tag architecture --tag runtime

foundry memory add fact    --title "…" --content "…"
foundry memory add lesson  --title "…" --content "…"
```

Categories are `decision`, `fact` and `lesson`. `--title` and `--content` are
required; `--tag` is repeatable and `--source` defaults to `human`.

```bash
foundry memory list
foundry memory list --category decision
foundry memory list --tag architecture
foundry memory list --json
```

Listing is newest-first and deterministic.

### Brief a new AI session

```bash
foundry resume
foundry resume --format markdown
foundry resume --format json
foundry resume --format markdown --output briefing.md
```

Assembles project identity, state, Git status, memory, condensed operating rules
and available engines into one briefing, so an AI engineer can start work without
reading the whole repository. `--output` writes atomically and refuses to replace
an existing file without `--force`.

### Version

```bash
foundry version
foundry --version
```

## The runtime directory

```text
.foundry/
├── config.yaml          # runtime behaviour and document locations
├── project.yaml         # durable project identity
├── state.yaml           # lifecycle, phase, goal, milestone, progress
├── constitution.md      # the rules every AI engineer follows (yours to edit)
├── memory/              # decisions.yaml, facts.yaml, lessons.yaml
├── context/current.md   # what is happening right now (yours to edit)
├── runs/                # controlled-execution run store: config, index, runs/, worktrees/, locks/
└── locks/               # ephemeral, git-ignored
```

State, constitution, context and memory are version-controlled on purpose: a
clone should carry the project's identity with it.

## Documentation

- [Runtime architecture](docs/architecture/runtime.md)
- [Project generator](docs/architecture/project-generator.md)
- [AI organization](docs/architecture/ai-organization.md)
- [ORCH adapter](docs/architecture/orch-adapter.md)
- [Work management](docs/architecture/work-management.md)
- [Controlled provider execution](docs/architecture/controlled-execution.md)
- [ADR 0001: Project-local runtime](docs/adr/0001-project-local-runtime.md)
- [ADR 0002: YAML state store](docs/adr/0002-yaml-state-store.md)
- [ADR 0003: Human-editable constitution](docs/adr/0003-human-editable-constitution.md)
- [ADR 0004: Embedded project templates](docs/adr/0004-embedded-project-templates.md)
- [ADR 0005: Staged project generation](docs/adr/0005-staged-project-generation.md)
- [ADR 0006: Generated project runtime](docs/adr/0006-generated-project-runtime.md)
- [ADR 0007: Self-contained container health check](docs/adr/0007-self-contained-container-health-check.md)
- [ADR 0008: Project-local AI organization](docs/adr/0008-project-local-ai-organization.md)
- [ADR 0009: Role catalog and agent files](docs/adr/0009-role-catalog-and-agent-files.md)
- [ADR 0010: Non-destructive agent termination](docs/adr/0010-non-destructive-agent-termination.md)
- [ADR 0011: Foundry authoritative over ORCH sync](docs/adr/0011-foundry-authoritative-orch-sync.md)
- [ADR 0012: Plan before ORCH mutation](docs/adr/0012-plan-before-orch-mutation.md)
- [ADR 0013: Non-destructive ORCH drift policy](docs/adr/0013-non-destructive-orch-drift-policy.md)
- [ADR 0014: Project-local goals and tasks](docs/adr/0014-project-local-goals-and-tasks.md)
- [ADR 0015: Dependency-driven execution plans](docs/adr/0015-dependency-driven-execution-plans.md)
- [ADR 0016: Planning without provider execution](docs/adr/0016-planning-without-provider-execution.md)
- [ADR 0017: Explicit approval before provider execution](docs/adr/0017-explicit-approval-before-provider-execution.md)
- [ADR 0018: Isolated worktree per execution run](docs/adr/0018-isolated-worktree-per-execution-run.md)
- [ADR 0019: Provider runs do not complete tasks](docs/adr/0019-provider-runs-do-not-complete-tasks.md)

## Development

```bash
gofmt -w .
go vet ./...
go test ./...
```
