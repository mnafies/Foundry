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
├── runs/                # ephemeral, git-ignored
└── locks/               # ephemeral, git-ignored
```

State, constitution, context and memory are version-controlled on purpose: a
clone should carry the project's identity with it.

## Documentation

- [Runtime architecture](docs/architecture/runtime.md)
- [Project generator](docs/architecture/project-generator.md)
- [ADR 0001: Project-local runtime](docs/adr/0001-project-local-runtime.md)
- [ADR 0002: YAML state store](docs/adr/0002-yaml-state-store.md)
- [ADR 0003: Human-editable constitution](docs/adr/0003-human-editable-constitution.md)
- [ADR 0004: Embedded project templates](docs/adr/0004-embedded-project-templates.md)
- [ADR 0005: Staged project generation](docs/adr/0005-staged-project-generation.md)
- [ADR 0006: Generated project runtime](docs/adr/0006-generated-project-runtime.md)
- [ADR 0007: Self-contained container health check](docs/adr/0007-self-contained-container-health-check.md)

## Development

```bash
gofmt -w .
go vet ./...
go test ./...
```
