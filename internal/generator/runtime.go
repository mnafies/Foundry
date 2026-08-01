package generator

import (
	"context"
	"fmt"
	"strings"

	"github.com/mnafies/foundry/internal/constitution"
	"github.com/mnafies/foundry/internal/delivery"
	"github.com/mnafies/foundry/internal/memory"
	"github.com/mnafies/foundry/internal/orchsync"
	"github.com/mnafies/foundry/internal/organization"
	"github.com/mnafies/foundry/internal/project"
	"github.com/mnafies/foundry/internal/run"
	"github.com/mnafies/foundry/internal/runtime"
	"github.com/mnafies/foundry/internal/state"
	"github.com/mnafies/foundry/internal/storage"
	"github.com/mnafies/foundry/internal/work"
)

// initializeRuntime creates and customizes the generated project's Foundry
// runtime.
//
// The runtime files themselves are produced by the existing runtime engine —
// the generator never writes config.yaml, state.yaml or memory files itself.
// It then adjusts what only the generator knows: the project's real name, the
// selected provider and orchestrator, the starting state, and the stack rules
// appended to the constitution.
func initializeRuntime(ctx context.Context, root string, spec Specification, opts Options) error {
	if _, err := runtime.Init(ctx, root, runtime.Options{
		Clock: opts.clock(),
		IDs:   opts.ids(),
		Exec:  opts.executor(),
	}); err != nil {
		return fmt.Errorf("%w: %w", ErrRuntimeFailed, err)
	}

	if err := customizeRuntime(root, spec, opts); err != nil {
		return fmt.Errorf("%w: %w", ErrRuntimeFailed, err)
	}
	if err := seedMemory(root, spec, opts); err != nil {
		return fmt.Errorf("%w: %w", ErrRuntimeFailed, err)
	}
	if err := initializeOrganization(ctx, root, spec, opts); err != nil {
		return fmt.Errorf("%w: %w", ErrRuntimeFailed, err)
	}
	if err := initializeOrch(ctx, root, spec, opts); err != nil {
		return fmt.Errorf("%w: %w", ErrRuntimeFailed, err)
	}
	if err := initializeWork(root); err != nil {
		return fmt.Errorf("%w: %w", ErrRuntimeFailed, err)
	}
	if err := initializeExecution(root); err != nil {
		return fmt.Errorf("%w: %w", ErrRuntimeFailed, err)
	}
	if err := initializeDelivery(root); err != nil {
		return fmt.Errorf("%w: %w", ErrRuntimeFailed, err)
	}
	return nil
}

// initializeWork scaffolds the project's goal/task/plan storage.
//
// It creates the directory structure and default policy config only — no
// goal or task is created here. Deciding what to build is the project
// owner's first real act, not something generation should invent on their
// behalf.
func initializeWork(root string) error {
	_, err := work.NewRepository(root).Ensure()
	return err
}

// initializeExecution scaffolds the project's controlled-execution run
// store: config.yaml, an empty index, and the runs/worktrees/locks
// directories. It never creates a run — a generated project is never handed
// a fake, pre-existing execution history.
func initializeExecution(root string) error {
	_, err := run.NewRepository(root).Ensure()
	return err
}

// initializeDelivery scaffolds the project's reviewed-delivery store:
// config.yaml, an empty index, and the deliveries/locks directories. It
// never creates a delivery — a generated project is never handed a fake,
// pre-existing review or integration history.
func initializeDelivery(root string) error {
	_, err := delivery.NewRepository(root).Ensure()
	return err
}

// initializeOrch wires the ORCH execution backend into a generated project.
//
// It records the integration and prepares the workspace, but never
// synchronises: staffing decisions and the first sync belong to the project's
// owner, not to generation.
func initializeOrch(ctx context.Context, root string, spec Specification, opts Options) error {
	if !spec.Runtime.Orch {
		return nil
	}

	service := orchsync.NewService(root, orchsync.Options{
		Clock: opts.clock(), IDs: opts.ids(), Exec: opts.executor(),
	})
	_, err := service.Init(ctx, orchsync.InitOptions{
		AllowUnavailable: spec.Runtime.OrchAllowUnavailable,
	})
	return err
}

// initializeOrganization founds the generated project's AI organization,
// through the organization service rather than by writing its files here.
//
// It hires nobody: a generated project gets the structure to employ AI
// engineers, and the decision about who to employ stays with its owner.
func initializeOrganization(ctx context.Context, root string, spec Specification, opts Options) error {
	if !spec.Runtime.Organization {
		return nil
	}

	service := organization.NewService(root, organization.Options{
		Clock: opts.clock(),
		IDs:   opts.ids(),
		Exec:  opts.executor(),
	})

	_, err := service.Init(ctx, organization.InitOptions{
		Name:            organization.DefaultName(spec.Project.Name),
		Mission:         "Build and maintain " + spec.Project.Name + ": " + spec.Project.Description,
		DefaultProvider: string(spec.Runtime.Provider),
	})
	return err
}

// customizeRuntime rewrites the generated runtime documents to describe this
// project rather than a generic one.
func customizeRuntime(root string, spec Specification, opts Options) error {
	layout := runtime.NewLayout(root)
	now := opts.clock().Now().UTC()

	// config.yaml: persist the selected engines. "auto" is kept as "auto" so a
	// project stays portable — it must not be pinned to whichever provider the
	// generating machine happened to have installed.
	var cfg runtime.Config
	if err := storage.ReadYAML(layout.ConfigPath(), &cfg); err != nil {
		return err
	}
	cfg.Runtime.Provider = string(spec.Runtime.Provider)
	cfg.Runtime.Orchestrator = string(spec.Runtime.Orchestrator)
	if err := storage.WriteYAML(layout.ConfigPath(), cfg); err != nil {
		return err
	}

	paths, err := layout.Resolve(cfg)
	if err != nil {
		return err
	}

	// project.yaml: the runtime derives a name from the directory, which is
	// the staging directory during generation. Replace it with the real one.
	var metadata project.Metadata
	if err := storage.ReadYAML(paths.Project, &metadata); err != nil {
		return err
	}
	metadata.Name = spec.Project.Name
	metadata.Repository.DefaultBranch = spec.Git.DefaultBranch
	metadata.UpdatedAt = now
	if err := storage.WriteYAML(paths.Project, metadata); err != nil {
		return err
	}

	// state.yaml: a generated project starts at inception with a concrete goal.
	generated := state.Default(now)
	generated.Phase = state.PhaseInception
	generated.CurrentGoal = "Establish the initial " + spec.Project.Name + " foundation"
	generated.CurrentMilestone = "v0.1"
	generated.CurrentSprint = 1
	if err := storage.WriteYAML(paths.State, generated); err != nil {
		return err
	}

	if err := storage.WriteText(paths.Context, generatedContext(spec)); err != nil {
		return err
	}
	return storage.WriteText(paths.Constitution, generatedConstitution(spec))
}

// generatedConstitution is the standard constitution plus the rules this
// generated stack must keep true.
func generatedConstitution(spec Specification) string {
	base := constitution.Default(spec.Project.Name)
	if spec.Stack.Type != StackGoAPI {
		return base
	}

	var rules strings.Builder
	rules.WriteString("\n## Generated Stack Rules\n\n")
	rules.WriteString("- Application startup stays in `cmd/api`; it owns signals and exit codes only.\n")
	rules.WriteString("- Business logic stays under `internal/`, never in entry points or handlers.\n")
	rules.WriteString("- `GET /health` must remain available: it is the deployment contract.\n")
	rules.WriteString("- Configuration is read once, at startup, into typed values.\n")
	if spec.Deployment.Type == DeploymentCompose {
		rules.WriteString("- Local and containerised startup must stay equivalent.\n")
		rules.WriteString("- The container runs as a non-root user and carries no source code.\n")
	}
	rules.WriteString("- Prefer the standard library; justify every dependency in a decision record.\n")

	return base + rules.String()
}

// generatedContext is the starting current-context document.
func generatedContext(spec Specification) string {
	var out strings.Builder

	out.WriteString("# Current Context\n\n## Current Objective\n\n")
	fmt.Fprintf(&out, "Establish the initial %s foundation.\n\n", spec.Project.Name)

	out.WriteString("## In Progress\n\n")
	switch spec.Stack.Type {
	case StackGoAPI:
		out.WriteString("The generated Go service runs and answers `GET /health`. ")
		out.WriteString("Nothing product-specific has been built yet.\n\n")
	default:
		out.WriteString("The project has documentation and Foundry state, and no code yet.\n\n")
	}

	out.WriteString("## Blockers\n\nNone.\n\n## Next Actions\n\n")
	out.WriteString("- Replace the placeholder sections of `PRODUCT.md` with the real product definition.\n")
	out.WriteString("- Choose the first capability and record it in `ROADMAP.md`.\n")
	if spec.Stack.Type == StackGoAPI {
		out.WriteString("- Add the first feature package under `internal/`, beside `health`.\n")
	}
	out.WriteString("- Record decisions as they are made: `foundry memory add decision`.\n")

	return out.String()
}

// seedMemory records what the generator actually decided and knows, through
// the memory engine rather than by writing YAML.
//
// Only decisions that correspond to real selections are stored: a project
// generated with --deployment none must not claim it chose Docker Compose.
func seedMemory(root string, spec Specification, opts Options) error {
	rt, err := runtime.Open(root, runtime.LoadOptions{Clock: opts.clock(), IDs: opts.ids()})
	if err != nil {
		return err
	}

	type entry struct {
		category memory.Category
		input    memory.Input
	}
	var entries []entry

	if spec.Stack.Type == StackGoAPI {
		entries = append(entries, entry{memory.Decision, memory.Input{
			Title:   "Use Go for the initial API stack",
			Content: "The initial " + spec.Project.Name + " service is written in Go using only the standard library, so the project starts with no supply chain to maintain.",
			Tags:    []string{"architecture", "stack"},
			Source:  memory.SourceAgent,
		}})
	}

	entries = append(entries, entry{memory.Decision, memory.Input{
		Title:   "Use project-local Foundry runtime",
		Content: "Project identity, state, rules and memory live in .foundry/ inside this repository, so a clone carries the project's context with it.",
		Tags:    []string{"foundry", "runtime"},
		Source:  memory.SourceAgent,
	}})

	if spec.Deployment.Type == DeploymentCompose {
		entries = append(entries, entry{memory.Decision, memory.Input{
			Title:   "Use Docker Compose for standalone deployment",
			Content: "The project ships a multi-stage Dockerfile and a Compose file so it runs the same way locally and in a container.",
			Tags:    []string{"deployment", "docker"},
			Source:  memory.SourceAgent,
		}})
	}

	if spec.Project.Module != "" {
		entries = append(entries, entry{memory.Fact, memory.Input{
			Title:   "Project module is " + spec.Project.Module,
			Content: "Go imports within this project are rooted at " + spec.Project.Module + ".",
			Tags:    []string{"go", "module"},
			Source:  memory.SourceAgent,
		}})
	}

	if spec.Stack.Type == StackGoAPI {
		entries = append(entries,
			entry{memory.Fact, memory.Input{
				Title:   fmt.Sprintf("Default API port is %d", DefaultPort),
				Content: fmt.Sprintf("The service listens on %d unless PORT overrides it.", DefaultPort),
				Tags:    []string{"api", "configuration"},
				Source:  memory.SourceAgent,
			}},
			entry{memory.Fact, memory.Input{
				Title:   "Health endpoint is GET /health",
				Content: "GET /health returns 200 with {\"status\":\"ok\",\"service\":\"" + spec.Project.Slug + "\",\"version\":\"dev\"} and is the deployment contract.",
				Tags:    []string{"api", "health"},
				Source:  memory.SourceAgent,
			}},
		)
	}

	// Lessons are deliberately left empty: a freshly generated project has not
	// learned anything yet, and inventing a lesson would devalue the category.
	for _, e := range entries {
		if _, err := rt.Memory.Add(e.category, e.input); err != nil {
			return err
		}
	}
	return nil
}
