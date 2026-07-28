# AI Organization

Every Foundry project can employ an AI engineering organization: departments,
a role catalog, and the agents filling those roles. It lives in
`.foundry/organization/` and is an **optional extension** of runtime schema
version 1 — a project without one is completely valid.

## Directory

```text
.foundry/organization/
├── organization.yaml     # identity, leadership, policies
├── roles.yaml            # the catalog of jobs this project hires for
├── departments.yaml      # the org structure
└── agents/
    ├── .gitkeep
    └── agt_<id>_<slug>.yaml   # one file per AI engineer
```

An agent's file name is fixed when it is hired, from its ID and slug. Renaming
an agent rewrites that same file rather than creating a second one, and nothing
is ever deleted.

## Organization model

```yaml
version: 1
organization:
  id: org_...
  name: SecureLens AI Engineering
  project_id: prj_...          # must match .foundry/project.yaml
  mission: Build and maintain SecureLens.
  status: active
  created_at: ...
  updated_at: ...
leadership:
  founder: human
  cto_agent_id: agt_...        # empty until a CTO is hired
policies:
  default_provider: auto
  require_review: true
  require_tests: true
  max_active_agents: 20
```

The organization ID and creation date survive re-initialization, including
`--force`: they are identity, not regenerable defaults.

## Department hierarchy

Executive sets direction. Product, Architecture and Documentation report to it
directly. The disciplines that ship and protect the code sit under Engineering,
because they are part of building the product rather than parallel to it.

```text
Executive
├── Product
├── Architecture
├── Engineering
│   ├── Security
│   ├── Quality Assurance
│   └── DevOps
└── Documentation
```

Department IDs and slugs are unique, parents must exist, and the hierarchy is
checked for cycles with a bounded walk.

## Role catalog

Thirteen built-in roles: `cto`, `architect`, `engineering-manager`, `backend`,
`frontend`, `connector`, `scanner`, `security`, `qa`, `devops`, `product`,
`reviewer`, `documentation`.

Each role declares its department, a recommended provider, responsibilities,
capabilities, which roles may manage it, whether it manages agents, and whether
it reviews. Hiring reads the catalog and never switches on a role key, so
adding a role is a data change, not a code change.

Two rules the catalog enforces on itself: every `allowed_managers` entry must
be a real role that actually manages agents, and the `cto` has no allowed
managers at all — it answers to the founder.

## Agent model

```yaml
version: 1
id: agt_...
slug: backend-engineer
name: Backend Engineer
role: backend
department: engineering
provider: codex          # always concrete, never "auto"
adapter: codex           # reserved for the future ORCH adapter
status: active
reports_to: agt_...      # empty means the founder
manager_role: cto
mission: ...
responsibilities: [...]  # role defaults + explicit extras, de-duplicated
capabilities: [...]
working_rules:
  require_tests: true
  require_review: true
  allow_direct_main_changes: false
created_at: ...
updated_at: ...
```

## Provider assignment

Supported: `auto`, `claude`, `codex`, `gemini`, `shell`.

1. An explicit `--provider` wins, and must be installed unless
   `--allow-unavailable` is passed.
2. `auto` prefers the role's recommendation when it is installed.
3. Otherwise it falls back to any installed AI provider, in the fixed order
   Claude → Codex → Gemini, and says so.
4. With nothing installed, the recommendation is still **recorded** — so the
   organization stays portable — and the agent is hired `inactive` with a clear
   explanation.

The agent file always stores a concrete provider; only the organization's
`default_provider` policy may remain `auto`. That is what keeps a project
behaving the same on a teammate's machine.

Foundry never reads provider credentials, never stores tokens, and never
invokes a provider in this release.

## Reporting hierarchy

A manager must exist, be `active`, hold a role that manages agents, and be
allowed by the report's role. An agent can never report to itself.

Cycles are prevented on write (`WouldCycle` before every hire and update) and
detected on read (`DetectCycle` during validation and chart building). Both
walks are bounded by the roster size, so even a hand-corrupted file cannot spin.
`org chart` refuses to draw a cyclic hierarchy and points at `org validate`.

## Agent lifecycle

```text
active ⇄ inactive ⇄ suspended  →  terminated
```

`terminated` is terminal. `foundry org fire` transitions an agent to it and
**preserves the agent file** — an organization's history is part of its value,
and a terminated agent is evidence of what was tried. Firing a manager with
active reports is refused unless `--reassign-to` names a valid active
replacement; reports are moved before the manager leaves, so the hierarchy is
never briefly pointing at someone who has gone. Leadership references are
cleared or reassigned in the same operation.

Terminated agents release their slug and their capacity.

## Validation

`foundry org validate` checks: schema versions, organization identity and
timestamps, project-ID linkage, department uniqueness and acyclicity, role
catalog integrity, agent records, unique IDs and active slugs, known roles,
departments and providers, manager existence and status, role–manager rules,
reporting cycles, capacity against policy, and leadership references. It exits
non-zero when invalid and never panics on hand-edited YAML.

## Status and resume integration

`foundry status` gains an Organization section: initialized, name, active
agents, departments, review policy. An absent organization is reported as
"Not initialized" with the command to run — it never makes a project not ready.
A **corrupt** organization does: it is reported as invalid and added to the
status issues.

`foundry resume` carries the organization into a new AI session — the team,
their providers, reporting lines and the review policy — so a session knows who
else works here. An absent organization renders "Not initialized"; a malformed
one refuses to be summarised, because a briefing that invents a team is worse
than one that admits it cannot read the files.

## Generated projects

`foundry init` creates an organization by default, named `<Project> AI
Engineering` and carrying the generator's provider default. It hires nobody.
`--no-organization` skips it; the project still validates, and `foundry org
init` can be run later.

## Memory and context

Material events are recorded through the memory engine: organization founded,
agent hired, provider reassigned, reporting line changed, agent terminated with
its reason. Listing and validating record nothing — memory is for what happened,
not for what was looked at.

The project's `context/current.md` belongs to the operator. Foundry owns exactly
the block between `<!-- foundry:organization:begin -->` and
`<!-- foundry:organization:end -->` and copies everything else through
untouched; a document with no markers gains the block at the end. Resume strips
that managed block before embedding the context, since the briefing renders the
organization from live data.

## Future ORCH mapping

Agent records already carry what an orchestrator needs: `adapter`, `provider`,
`role`, `department`, `reports_to`, `capabilities` and `working_rules`. No ORCH
task IDs, workspace paths or team objects exist yet, and nothing invokes ORCH.

## Security boundaries

- Agent file names are sanitised and resolved through `storage.SafeJoin`;
  anything path-like is refused.
- Symlinked agent files are refused rather than followed.
- Every string and list is bounded (names 120, missions 4000, slugs 80,
  responsibilities 100 × 500 chars, capabilities 100 × 120 chars, agents capped
  at 200 however generous a project's own policy is).
- Control characters are rejected in every text field.
- YAML is data: nothing in an organization file is executed, templated or
  interpolated into a command.
- No credentials are read or stored; no environment is printed; no provider is
  invoked.
- Files are written atomically through `internal/storage`, `0644`, never
  world-writable, and `--force` backs up whatever it replaces.
