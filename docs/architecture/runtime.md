# Foundry Runtime

The runtime is the project-local memory of a Foundry project: identity, state,
rules, context and durable memory, stored inside the repository so every AI
session — and every human — starts from the same truth.

## Runtime directory

`foundry runtime init` creates `.foundry/` in the repository root:

```text
.foundry/
├── config.yaml          # how this project's runtime behaves, and where its documents live
├── project.yaml         # durable project identity
├── state.yaml           # where the project currently stands
├── constitution.md      # durable rules every AI engineer follows
├── .gitignore           # ignores ephemeral runtime output only
├── memory/
│   ├── decisions.yaml   # choices made, and why
│   ├── facts.yaml       # established truths about the project
│   └── lessons.yaml     # what went wrong, and what to do instead
├── context/
│   └── current.md       # what is happening right now (human-editable)
├── runs/                # per-run artifacts (ephemeral, git-ignored)
└── locks/               # coordination locks (ephemeral, git-ignored)
```

`.foundry` — not `.ai` — is deliberate. Later integrations may generate `.ai/`
or `.orchestry/` for other tools; Foundry must never contend for a namespace it
does not own.

### What is version-controlled

State, constitution, context and memory are **tracked on purpose**: they are the
project's durable identity, and a teammate cloning the repository should inherit
them. Only `runs/`, `locks/` and `backups/` are ignored.

## Source-of-truth files

| File | Owner | Source of truth for |
| --- | --- | --- |
| `config.yaml` | Foundry | runtime behaviour and document locations |
| `project.yaml` | Foundry | project ID, name, repository, timestamps |
| `state.yaml` | Foundry + operators | lifecycle, phase, goal, milestone, sprint, task counts, last run |
| `constitution.md` | operators | the rules AI engineers must follow |
| `context/current.md` | operators | the current objective, blockers and next actions |
| `memory/*.yaml` | Foundry (`memory add`) | decisions, facts, lessons |

YAML is the source of truth for the v0.1 runtime. There is no database: the
files are diffable, reviewable and mergeable, which is what a team — human and
AI — needs from project state at this stage.

## Schema versioning

Every structured file carries `version: 1`. Supported versions are declared
centrally in `internal/schema`.

Foundry **never migrates silently**. On an unsupported version:

- `runtime validate` fails and names the file and version,
- `status` surfaces the same failure through its runtime checks,
- `resume` refuses to build a briefing, because a misread project produces
  misleading context — worse than no context.

Migrations will be added as explicit, opt-in steps; the models are shaped so a
version bump can be handled per document rather than repository-wide.

## Project root discovery

`internal/project.Discover` walks upward from a starting directory until it
finds a `.git` marker, and returns the absolute repository root.

- The marker is a **directory** in a normal clone and a **regular file**
  (`gitdir: …`) in a linked worktree or submodule. Both are accepted.
- Discovery does not shell out to `git rev-parse`, so it works with no Git
  installed and cannot be influenced by Git configuration.
- Outside a repository it returns the typed `ErrNotARepository`.

Every command resolves the root through this one function; no command re-derives
it.

## Memory categories

| Category | Holds | Example |
| --- | --- | --- |
| `decision` | a choice and its reasoning | "Use YAML for v0.1 state" |
| `fact` | an established truth | "The module path is `github.com/mnafies/foundry`" |
| `lesson` | something learned the hard way | "Placeholder output is not completion" |

Entries carry a stable ID, title, content, tags, source, and creation/update
timestamps. Listing is newest-first, with ties broken by ID so output is
deterministic. Limits (documented in `internal/memory`): 200-character titles,
8000-character content, 16 tags, 1000 entries per category.

Memory is **data**. It is stored, filtered and rendered — never executed, never
interpreted as instructions to Foundry itself.

## Readiness rules

`foundry doctor` judges the *machine*. `foundry status` judges *this project on
this machine*:

| Requirement | Effect when missing |
| --- | --- |
| Valid runtime (all `runtime validate` checks) | not ready |
| Loadable project state | not ready |
| At least one AI provider (Claude Code, Codex, Gemini) | not ready |
| ORCH | recommended; never blocks readiness |
| Docker | recommended; not part of project readiness |

A degraded environment renders normally and explains itself; `status` is
informational and exits zero. `runtime validate` is a gate and exits non-zero
when the runtime is invalid.

## Resume generation

`foundry resume` composes a briefing from the loaded runtime plus live
inspection:

1. project identity and state,
2. Git branch, working-tree cleanliness and up to five recent commits,
3. current context,
4. decisions, facts and lessons (10 per category),
5. condensed constitution rules (20 max),
6. available providers and orchestrator,
7. a recommended next action derived from issues, blocked work and the goal.

Gathering (`resume.Build`) is separate from rendering (`resume.Render`), and all
three formats — `terminal`, `markdown`, `json` — are deterministic and free of
ANSI styling, because a briefing may be written to a file and consumed by
another tool. `--output` writes atomically and refuses to replace an existing
file or a directory without `--force`.

## Security boundaries

- **Path traversal.** Every configured path is resolved through
  `storage.SafeJoin`, which refuses absolute paths, `~`, null bytes and anything
  resolving outside `.foundry`. `config.yaml` arrives with a cloned repository
  and is treated as untrusted input.
- **No credentials.** Foundry stores no provider tokens, reads no credential
  files and never prints environment variables. Detection is presence-only.
- **Data, not code.** YAML and Markdown in the runtime are parsed as data and
  never executed.
- **Size limits.** Documents are capped at 4 MiB; memory entries have their own
  field limits.
- **Safe permissions.** Files are written `0644`, directories `0755` — never
  group- or world-writable.
- **No destructive writes.** Writes are atomic (temp file + rename), user files
  are preserved unless `--force`, and `--force` backs up every non-empty file it
  replaces to `.foundry/backups/<timestamp>/`.
- **No shell.** Git runs as `git -C <root> …` with an explicit argument array.

## Package boundaries

```text
cmd/                        thin Cobra layer: parse, delegate, render
internal/runtime            .foundry lifecycle: layout, config, init, validate, load
internal/project            root discovery and project identity
internal/state              project state model
internal/memory             durable memory engine
internal/constitution       default rules and rule extraction
internal/status             project readiness (composes runtime + doctor)
internal/resume             briefing gathering and rendering
internal/storage            atomic typed file I/O and path safety
internal/git                repository inspection through the executor
internal/exec               the only place processes are spawned
internal/doctor             host tool detection (unchanged by this work)
internal/schema             supported schema versions
internal/clock, internal/id injected time and identifiers
internal/ui                 terminal rendering
```

Dependencies flow one way: `cmd → status/resume → runtime → domain → storage/exec`.
No cycles, no `utils` package, no global mutable state.

## Future migration path

1. Add version `2` to `internal/schema`, keeping `1` supported.
2. Add a per-document migration step invoked explicitly (a `foundry runtime
   migrate` command), never implicitly on read.
3. Back up the runtime to `.foundry/backups/<timestamp>/` before migrating —
   the mechanism already exists and is used by `runtime init --force`.
4. Keep `validate` capable of reading both versions during the transition, so a
   half-migrated team is diagnosable.
