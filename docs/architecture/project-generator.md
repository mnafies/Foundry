# Project Generator

`foundry init <project-name>` creates a complete, production-ready project:
application code, tests, documentation, AI operating rules, development
tooling, a Git repository and a Foundry runtime.

The generator's central promise is that a project either arrives whole or does
not arrive at all. Everything is assembled and validated in a staging
directory, and only a project that builds, passes its own tests and validates
its own runtime is moved to the destination.

## Specification model

Command flags are translated into a typed `Specification` exactly once, by
`BuildSpecification`. Nothing downstream — no phase, no template — reads a
Cobra flag.

```go
type Specification struct {
    SchemaVersion int
    Project       ProjectSpec     // name, slug, package, env prefix, module, directory, created_at
    Stack         StackSpec       // type, language, language version, framework
    Deployment    DeploymentSpec  // type, service and container name, ports
    Runtime       RuntimeSpec     // provider, orchestrator
    Git           GitSpec         // enabled, default branch
}
```

Defaults, enum parsing and compatibility checks all live in that one function,
so a specification is trustworthy wherever it travels.

## Naming rules

A project name is normalised once, into every form the project needs:

| Form | `SecureLens` | `Secure Lens` | Used for |
| --- | --- | --- | --- |
| Display | `SecureLens` | `Secure Lens` | prose, titles, commit message |
| Directory | `SecureLens` | `Secure Lens` | the destination directory |
| Slug | `securelens` | `secure-lens` | URLs, containers, module paths |
| Package | `securelens` | `securelens` | Go identifiers |
| EnvPrefix | `SECURELENS` | `SECURELENS` | environment variable namespace |
| Docker | `securelens` | `secure-lens` | Compose project and container names |

The directory keeps the display name verbatim: an operator who types
`foundry init SecureLens` expects a `SecureLens/` directory, not `securelens/`.

Rejected: empty names, `.` and `..`, path separators, traversal sequences,
control characters, leading hyphens, names that normalise to nothing, reserved
Windows device names (`CON`, `NUL`, `COM1`…), and names longer than 64
characters. The error for a path separator points at `--directory`, which is
the flag that does what the operator was attempting.

`--directory` may contain separators and is validated independently, as a path.

## Module validation

Module paths are untrusted input: they end up in `go.mod` and in every import
statement. Validation is permissive about hosts — private and self-hosted paths
must work — and strict about shapes that break builds:

Accepted: `github.com/mnafies/securelens`, `gitlab.example.com/platform/service`,
`example.com/securelens`, `gopkg.in/yaml.v3`.

Rejected: URL schemes, whitespace, leading or trailing slashes, empty path
elements, `.` and `..` elements, backslashes, control characters, unsupported
characters, and anything over 255 characters.

When no module is supplied for a Go project, Foundry derives
`example.com/<slug>`: an obviously-a-placeholder path is better than guessing a
host the project does not own.

## Template manifest

Foundry never scans a directory and generates whatever it finds. Each stack
declares a typed manifest, embedded in the binary:

```yaml
version: 1
name: go-api
files:
  - source: common/README.md.tmpl
    destination: README.md
  - source: projects/go-api/scripts/dev.sh.tmpl
    destination: scripts/dev.sh
    executable: true
  - source: projects/go-api/Dockerfile.tmpl
    destination: Dockerfile
    when:
      deployment: [docker-compose]
```

Validated on load: a supported manifest version, a non-empty name and file
list, an existing non-directory source for every entry, relative destinations
that cannot escape the project, and no two entries claiming the same
destination after normalisation.

`when` is a typed allow-list, not an expression language — templates must never
become a place where logic hides.

### Rendering

`text/template` with **no function map at all** and `missingkey=error`. A
template can read the specification and nothing else: no filesystem access, no
process execution, no arbitrary functions, no remote templates. Rendering is
deterministic — the same specification always produces the same bytes, in the
same order — and happens entirely in memory.

## Generation phases

1. Validate input and build the specification
2. Resolve and check the destination
3. Load the stack manifest
4. Render every template in memory
5. Verify required tools (Git always; Go for the `go-api` stack)
6. Create the staging workspace
7. Write the rendered files
8. Initialize the Git repository on `main`
9. Initialize the Foundry runtime through the existing runtime engine
10. Customize runtime metadata and seed initial memory
11. Format the generated Go code with the real `gofmt`
12. Validate the generated project
13. Stage and commit
14. Move the project into its destination, backing up anything replaced
15. Report

A dry run stops after step 4: everything is decided, nothing is written.

## Staging strategy

The staging directory is created **beside the destination**, so the final move
is a same-filesystem rename rather than a copy. It is created with `0700`
permissions while the project is being assembled.

- Destination does not exist → a single `os.Rename`: the project appears
  atomically.
- Destination exists (empty, or non-empty with `--force`) → files are merged in
  one at a time, backing up each existing file before it is replaced.

On any failure the staging directory is removed and the destination is left
exactly as it was. Cleanup runs on both paths, via `defer`.

## Conflict policy

| Destination | Without `--force` | With `--force` |
| --- | --- | --- |
| does not exist | generated | generated |
| exists, empty | generated | generated |
| exists, non-empty | refused, with the `--force` hint | generated, replaced files backed up |

`--force` **never deletes a directory**. It overwrites only the files Foundry
itself generates; anything else the operator had is left untouched. Every
non-empty file it replaces is copied to:

```text
<destination>/.foundry/backups/generator/<timestamp>/<original path>
```

Backups are written to a temporary sibling area first, because the destination
is in the middle of being written, then moved under `.foundry/backups` once the
project is in place. Every replacement is reported in the result's warnings.

## Runtime integration

The generator does not write `.foundry` files. It calls `runtime.Init` — the
same engine `foundry runtime init` uses — and then adjusts only what the
generator uniquely knows:

- `project.yaml`: the real project name (the runtime would otherwise derive one
  from the staging directory) and the default branch
- `config.yaml`: the selected provider and orchestrator. **`auto` stays
  `auto`** — pinning it to whichever provider the generating machine happens to
  have installed would make the project non-portable
- `state.yaml`: lifecycle `active`, phase `inception`, goal
  "Establish the initial `<name>` foundation", milestone `v0.1`, sprint 1
- `context/current.md`: a real starting context
- `constitution.md`: the standard constitution plus generated-stack rules
  (startup stays in `cmd/api`, business logic under `internal/`, `GET /health`
  stays available, local and containerised startup stay equivalent)

Initial memory is written through the memory engine, never as raw YAML, and
only for decisions actually made: a project generated with `--deployment none`
does not claim it chose Docker Compose. Lessons start empty — a new project has
not learned anything yet.

## Validation pipeline

Every gate runs in staging, before the project is allowed to exist:

| Gate | Failure means |
| --- | --- |
| Generated files | a manifest file is missing, escaped, or lost its executable bit |
| Template placeholders | `{{ .`, `{{-`, `<PROJECT_NAME>` or `TODO_GENERATOR` survived rendering |
| Foundry runtime | `runtime validate` does not pass on the generated project |
| Git repository | the repository is not on `main` |
| Go formatting | `gofmt -l` reports anything |
| Go build / vet / tests | the generated project does not build, vet clean, or pass its own tests |
| Docker Compose | `docker compose config` rejects the generated file |

Docker Compose is **skipped with a warning** when Docker is unavailable: Docker
is recommended to run a project, never required to create one. Ordinary `TODO`
comments are deliberately not flagged — a generated project is allowed to tell
its owner what to do next.

Tool detection reuses the doctor engine's checkers; the generator does not
detect anything itself.

## Git behaviour

- `git init -b main`, with a fallback to `symbolic-ref` for older Git. The
  branch is set explicitly, so the developer's `init.defaultBranch` cannot
  change what a generated project looks like.
- Files are staged with `git add -A`.
- The initial commit — `chore: initialize <name> with Foundry` — is created
  when Git can attribute it. Attribution is tested with
  `git var GIT_AUTHOR_IDENT`, which fails in exactly the cases where a commit
  would fail.
- Without an identity the repository is still initialized and the files remain
  **staged**; the result explains what happened and prints the exact command to
  finish the job. Foundry never writes global Git configuration.
- No remote is added. Nothing is pushed.

`--no-git` is refused for this release. The Foundry runtime anchors a project
to a repository, so a `--no-git` project would fail its own `runtime validate`
— and a flag that silently produces a broken project is worse than no flag.

## Security boundaries

- **Path traversal**: manifest destinations, project names, `--directory` and
  configured runtime paths are all validated; writes are confined to the
  staging directory and the destination.
- **Symlink escape**: the nearest existing ancestor of the destination is
  resolved, and a destination reached through a link that leaves the tree is
  refused. A destination that is itself a symlink is refused.
- **Forbidden destinations**: the filesystem root, the home directory itself,
  and any ancestor of the working directory.
- **No shell**: every tool is invoked with an argument array. No template value
  is ever interpolated into a command string.
- **Templates are data**: no functions, no filesystem, no network, no
  execution.
- **No secrets**: no credentials are read or stored, `.env` is git-ignored and
  only `.env.example` is generated.
- **Permissions**: files `0644`, executables `0755`, directories `0755`,
  staging `0700`. Nothing is world-writable.
- **Never destroys**: `--force` backs up before replacing and never removes an
  unknown file or directory.

## Versioning

The generator result (`ResultVersion`) and the template manifest
(`ManifestVersion`) are versioned independently of the application. Unsupported
manifest versions are refused, never migrated.
