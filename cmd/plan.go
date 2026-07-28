package cmd

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"

	"github.com/mnafies/foundry/internal/agent"
	"github.com/mnafies/foundry/internal/goal"
	"github.com/mnafies/foundry/internal/orchsync"
	"github.com/mnafies/foundry/internal/organization"
	"github.com/mnafies/foundry/internal/project"
	"github.com/mnafies/foundry/internal/runtime"
	"github.com/mnafies/foundry/internal/storage"
	"github.com/mnafies/foundry/internal/workplan"
)

// planResultVersion is the schema version of the plan commands' JSON output.
const planResultVersion = 1

func newPlanCommand() *cobra.Command {
	planCmd := &cobra.Command{
		Use:   "plan",
		Short: "Manage execution plans",
		Long: `An execution plan is a read-only, deterministic ordering of a goal's tasks:
which can run now, which must wait, and what stands in the way.

Building a plan never mutates a task, never invokes a provider and never
touches ORCH — it only reads what already exists.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return cmd.Help()
		},
	}
	planCmd.AddCommand(
		newPlanCreateCommand(),
		newPlanShowCommand(),
		newPlanListCommand(),
		newPlanValidateCommand(),
		newPlanExportCommand(),
	)
	return planCmd
}

func planService() (*workplan.Service, string, error) {
	root, err := project.DiscoverFromWD()
	if err != nil {
		return nil, "", err
	}
	return workplan.NewService(root, workplan.Options{}), root, nil
}

// agentNames resolves every agent ID to a display label, for rendering. It
// degrades gracefully to raw IDs when no organization exists.
func agentNames(root string) workplan.AgentNames {
	names := workplan.AgentNames{}
	svc := organization.NewService(root, organization.Options{})
	if ok, _ := svc.Initialized(); !ok {
		return names
	}
	snapshot, err := svc.Load()
	if err != nil {
		return names
	}
	for _, a := range snapshot.Agents {
		names[a.ID] = fmt.Sprintf("%s (%s)", a.Name, roleDisplay(snapshot, a))
	}
	return names
}

func roleDisplay(snapshot organization.Snapshot, a agent.Agent) string {
	if position, ok := snapshot.Roles.Find(a.Role); ok {
		return position.Name
	}
	return a.Role
}

// projectIDFor loads the project ID for the "orch" export format. An
// unreadable runtime degrades to an empty ID rather than failing the export.
func projectIDFor(root string) string {
	rt, err := runtime.Open(root, runtime.LoadOptions{})
	if err != nil {
		return ""
	}
	return rt.Project.ID
}

func goalTitle(root, goalID string) string {
	svc := goal.NewService(root, goal.Options{})
	g, err := svc.Show(goalID)
	if err != nil {
		return goalID
	}
	return g.Title
}

func newPlanCreateCommand() *cobra.Command {
	var (
		opts              workplan.CreateOptions
		includeUnassigned bool
		includeBlocked    bool
		asJSON            bool
		format            string
		output            string
	)

	createCmd := &cobra.Command{
		Use:     "create",
		Short:   "Build a new execution plan for a goal",
		Example: `  foundry plan create --goal build-securelens-mvp`,
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			flags := cmd.Flags()
			if flags.Changed("include-unassigned") {
				opts.IncludeUnassigned = &includeUnassigned
			}
			if flags.Changed("include-blocked") {
				opts.IncludeBlocked = &includeBlocked
			}

			service, root, err := planService()
			if err != nil {
				return planFailure(cmd, asJSON, err)
			}
			p, err := service.Create(cmd.Context(), opts)
			if err != nil {
				return planFailure(cmd, asJSON, err)
			}

			if asJSON || format == "json" {
				return writeJSON(cmd, planJSON(p))
			}
			names := agentNames(root)
			title := goalTitle(root, p.GoalID)
			var rendered string
			if format == "markdown" {
				rendered = workplan.RenderMarkdown(p, title, names)
			} else {
				rendered = workplan.RenderTerminal(p, title, names)
			}
			if output != "" {
				if err := os.WriteFile(output, []byte(rendered), 0o644); err != nil {
					return err
				}
			} else {
				fmt.Fprint(cmd.OutOrStdout(), rendered)
			}
			if !p.Ready() {
				return ErrReported
			}
			return nil
		},
	}

	flags := createCmd.Flags()
	flags.StringVar(&opts.Goal, "goal", "", "the goal to plan for (required)")
	flags.StringVar(&opts.Name, "name", "", "plan name")
	flags.StringVar(&opts.Strategy, "strategy", "", "dependency-first, priority-first or balanced")
	flags.BoolVar(&includeUnassigned, "include-unassigned", false, "force-include unassigned tasks")
	flags.BoolVar(&includeBlocked, "include-blocked", false, "include blocked tasks")
	flags.BoolVar(&opts.RequireOrch, "require-orch", false, "conflict when an assignee has no ORCH mapping")
	flags.StringVar(&output, "output", "", "write the rendering to this path instead of stdout")
	flags.StringVar(&format, "format", "terminal", "terminal, markdown or json")
	flags.BoolVar(&asJSON, "json", false, "emit JSON instead of human-readable output")
	return createCmd
}

func newPlanShowCommand() *cobra.Command {
	var (
		format string
		asJSON bool
	)

	showCmd := &cobra.Command{
		Use:   "show <plan-id|latest>",
		Short: "Show one execution plan",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			service, root, err := planService()
			if err != nil {
				return planFailure(cmd, asJSON, err)
			}
			p, err := service.Show(args[0])
			if err != nil {
				return planFailure(cmd, asJSON, err)
			}
			stale, _ := service.Stale(p)

			if asJSON || format == "json" {
				return writeJSON(cmd, planShowJSON(p, stale))
			}
			names := agentNames(root)
			title := goalTitle(root, p.GoalID)
			if format == "markdown" {
				fmt.Fprint(cmd.OutOrStdout(), workplan.RenderMarkdown(p, title, names))
			} else {
				fmt.Fprint(cmd.OutOrStdout(), workplan.RenderTerminal(p, title, names))
			}
			if stale {
				fmt.Fprintln(cmd.OutOrStdout(), "\nNote: this plan is stale — the goal, tasks or organization changed since it was built.")
			}
			return nil
		},
	}
	showCmd.Flags().StringVar(&format, "format", "terminal", "terminal, markdown, json or yaml")
	showCmd.Flags().BoolVar(&asJSON, "json", false, "emit JSON instead of human-readable output")
	return showCmd
}

func newPlanListCommand() *cobra.Command {
	var (
		filter workplan.Filter
		asJSON bool
	)

	listCmd := &cobra.Command{
		Use:   "list",
		Short: "List execution plans",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			service, root, err := planService()
			if err != nil {
				return planFailure(cmd, asJSON, err)
			}
			plans, err := service.List(filter)
			if err != nil {
				return planFailure(cmd, asJSON, err)
			}
			if asJSON {
				return writeJSON(cmd, planListJSON(service, plans))
			}
			printPlanList(cmd, service, root, plans)
			return nil
		},
	}
	flags := listCmd.Flags()
	flags.StringVar(&filter.Goal, "goal", "", "limit to a goal id")
	flags.StringVar(&filter.Status, "status", "", "limit to a status")
	flags.BoolVar(&asJSON, "json", false, "emit JSON instead of human-readable output")
	return listCmd
}

func newPlanValidateCommand() *cobra.Command {
	var (
		allowStale bool
		asJSON     bool
	)

	validateCmd := &cobra.Command{
		Use:   "validate <plan-id|latest>",
		Short: "Check an execution plan's structure and staleness",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			service, _, err := planService()
			if err != nil {
				return planFailure(cmd, asJSON, err)
			}
			p, err := service.Show(args[0])
			if err != nil {
				return planFailure(cmd, asJSON, err)
			}
			report := service.Validate(p)

			if asJSON {
				if err := writeJSON(cmd, planValidateJSON(report)); err != nil {
					return err
				}
			} else {
				printPlanValidation(cmd, report)
			}

			if !report.Valid() {
				return ErrReported
			}
			if report.Stale && !allowStale {
				return ErrReported
			}
			return nil
		},
	}
	validateCmd.Flags().BoolVar(&allowStale, "allow-stale", false, "do not fail on staleness alone")
	validateCmd.Flags().BoolVar(&asJSON, "json", false, "emit JSON instead of human-readable output")
	return validateCmd
}

func newPlanExportCommand() *cobra.Command {
	var (
		format string
		output string
		force  bool
	)

	exportCmd := &cobra.Command{
		Use:   "export <plan-id|latest>",
		Short: "Export an execution plan",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			service, root, err := planService()
			if err != nil {
				return err
			}
			p, err := service.Show(args[0])
			if err != nil {
				return err
			}
			f, err := workplan.ParseFormat(format)
			if err != nil {
				return err
			}

			projectID := projectIDFor(root)
			names := agentNames(root)
			title := goalTitle(root, p.GoalID)
			mappings := orchAgentMappings(root)

			content, err := workplan.Export(p, title, projectID, f, names, mappings)
			if err != nil {
				return err
			}

			if output == "" {
				fmt.Fprint(cmd.OutOrStdout(), content)
				return nil
			}
			if !force {
				if exists, _ := storage.Exists(output); exists {
					return fmt.Errorf("%w: %s (use --force to overwrite)", workplan.ErrExists, output)
				}
			}
			return os.WriteFile(output, []byte(content), 0o644)
		},
	}
	flags := exportCmd.Flags()
	flags.StringVar(&format, "format", "markdown", "markdown, json, yaml or orch")
	flags.StringVar(&output, "output", "", "write to this path instead of stdout")
	flags.BoolVar(&force, "force", false, "overwrite an existing file")
	return exportCmd
}

// orchAgentMappings resolves every Foundry agent's ORCH mapping, for the
// "orch" export format. It degrades to an empty map when ORCH is not
// integrated.
func orchAgentMappings(root string) map[string]workplan.AgentMapping {
	out := map[string]workplan.AgentMapping{}
	svc := orchsync.NewService(root, orchsync.Options{})
	if ok, _ := svc.Repository().Initialized(); !ok {
		return out
	}
	mappings, err := svc.Repository().LoadMappings()
	if err != nil {
		return out
	}
	for _, m := range mappings.Agents {
		out[m.FoundryAgentID] = workplan.AgentMapping{OrchAgentID: m.OrchAgentID}
	}
	return out
}

// planFailure renders a failure: structured in JSON mode, ordinary otherwise.
func planFailure(cmd *cobra.Command, asJSON bool, err error) error {
	if !asJSON {
		return err
	}
	payload := map[string]any{
		"version": planResultVersion,
		"status":  "error",
		"code":    workplan.Code(err),
		"message": err.Error(),
	}
	if writeErr := writeJSON(cmd, payload); writeErr != nil {
		return fmt.Errorf("%w (while reporting: %w)", err, writeErr)
	}
	return ErrReported
}
