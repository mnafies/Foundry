package cmd

import (
	"fmt"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"

	"github.com/mnafies/foundry/internal/organization"
	"github.com/mnafies/foundry/internal/orgchart"
	"github.com/mnafies/foundry/internal/project"
	"github.com/mnafies/foundry/internal/ui"
)

// orgResultVersion is the schema version of the org commands' JSON output.
const orgResultVersion = 1

func newOrgCommand() *cobra.Command {
	orgCmd := &cobra.Command{
		Use:   "org",
		Short: "Manage the project AI organization",
		Long: `The AI organization is the project's engineering company: the departments it
is structured into, the roles it hires for, and the AI engineers filling them.

It lives in .foundry/organization/ and is an optional extension of the runtime:
a project without one works exactly as before.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return cmd.Help()
		},
	}

	orgCmd.AddCommand(
		newOrgInitCommand(),
		newOrgHireCommand(),
		newOrgListCommand(),
		newOrgChartCommand(),
		newOrgShowCommand(),
		newOrgUpdateCommand(),
		newOrgFireCommand(),
		newOrgValidateCommand(),
	)
	return orgCmd
}

// orgService builds the organization service for the project containing the
// working directory. Every org command starts here, and none of them touches
// the filesystem itself.
func orgService() (*organization.Service, error) {
	root, err := project.DiscoverFromWD()
	if err != nil {
		return nil, err
	}
	return organization.NewService(root, organization.Options{}), nil
}

func newOrgInitCommand() *cobra.Command {
	var (
		opts   organization.InitOptions
		asJSON bool
	)

	initCmd := &cobra.Command{
		Use:   "init",
		Short: "Create the project's AI organization",
		Long: `Init founds the organization: metadata, the department structure, the
built-in role catalog and an empty agent registry.

It hires nobody by default — staffing is a separate, deliberate act — and is
idempotent: running it again preserves everything, including the organization's
identity and founding date.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			service, err := orgService()
			if err != nil {
				return orgFailure(cmd, asJSON, err)
			}

			result, err := service.Init(cmd.Context(), opts)
			if err != nil {
				return orgFailure(cmd, asJSON, err)
			}

			if asJSON {
				return writeJSON(cmd, orgInitJSON(result))
			}
			ui.NewPrinter(cmd.OutOrStdout()).OrganizationInit(result)
			return nil
		},
	}

	flags := initCmd.Flags()
	flags.StringVar(&opts.Name, "name", "", "organization name (default: \"<project> AI Engineering\")")
	flags.StringVar(&opts.Mission, "mission", "", "organization mission")
	flags.StringVar(&opts.DefaultProvider, "default-provider", "", "default provider: auto, claude, codex, gemini or shell")
	flags.IntVar(&opts.MaxAgents, "max-agents", 0, "maximum active agents (default 20)")
	flags.BoolVar(&opts.WithCTO, "with-cto", false, "also hire a Chief Technology Officer")
	flags.StringVar(&opts.CTOProvider, "cto-provider", "", "provider for the CTO when --with-cto is used")
	flags.BoolVar(&opts.Force, "force", false, "regenerate managed files, backing up what is replaced")
	flags.BoolVar(&asJSON, "json", false, "emit JSON instead of human-readable output")
	return initCmd
}

func newOrgHireCommand() *cobra.Command {
	var (
		opts   organization.HireOptions
		asJSON bool
	)

	hireCmd := &cobra.Command{
		Use:   "hire <role>",
		Short: "Hire an AI engineer into a role",
		Example: `  foundry org hire backend --provider codex
  foundry org hire reviewer --provider claude
  foundry org hire security --name "Application Security Engineer" --reports-to agt_cto`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			opts.Role = args[0]

			service, err := orgService()
			if err != nil {
				return orgFailure(cmd, asJSON, err)
			}

			result, err := service.Hire(cmd.Context(), opts)
			if err != nil {
				return orgFailure(cmd, asJSON, err)
			}

			if asJSON {
				return writeJSON(cmd, orgHireJSON(result))
			}
			ui.NewPrinter(cmd.OutOrStdout()).AgentHired(result)
			return nil
		},
	}

	flags := hireCmd.Flags()
	flags.StringVar(&opts.Name, "name", "", "display name (default: the role's name)")
	flags.StringVar(&opts.Slug, "slug", "", "agent slug (default: derived from the name)")
	flags.StringVar(&opts.Provider, "provider", "", "provider: auto, claude, codex, gemini or shell")
	flags.StringVar(&opts.Department, "department", "", "department slug (default: the role's department)")
	flags.StringVar(&opts.ReportsTo, "reports-to", "", "manager agent id or slug")
	flags.StringVar(&opts.Mission, "mission", "", "what this agent is for")
	flags.StringArrayVar(&opts.Capabilities, "capability", nil, "extra capability; repeatable")
	flags.StringArrayVar(&opts.Responsibilities, "responsibility", nil, "extra responsibility; repeatable")
	flags.BoolVar(&opts.AllowUnavailable, "allow-unavailable", false, "hire even when the provider is not installed")
	flags.BoolVar(&opts.Inactive, "inactive", false, "hire without activating the agent")
	flags.BoolVar(&asJSON, "json", false, "emit JSON instead of human-readable output")
	return hireCmd
}

func newOrgListCommand() *cobra.Command {
	var (
		filter organization.Filter
		asJSON bool
	)

	listCmd := &cobra.Command{
		Use:   "list",
		Short: "List the organization's AI engineers",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			service, err := orgService()
			if err != nil {
				return orgFailure(cmd, asJSON, err)
			}

			agents, err := service.List(filter)
			if err != nil {
				return orgFailure(cmd, asJSON, err)
			}
			snapshot, err := service.Load()
			if err != nil {
				return orgFailure(cmd, asJSON, err)
			}

			if asJSON {
				return writeJSON(cmd, orgListJSON(snapshot, agents))
			}
			ui.NewPrinter(cmd.OutOrStdout()).Agents(agents, snapshot.Departments)
			return nil
		},
	}

	flags := listCmd.Flags()
	flags.StringVar(&filter.Role, "role", "", "limit to a role")
	flags.StringVar(&filter.Department, "department", "", "limit to a department slug")
	flags.StringVar(&filter.Provider, "provider", "", "limit to a provider")
	flags.StringVar(&filter.Status, "status", "", "limit to a lifecycle status")
	flags.BoolVar(&asJSON, "json", false, "emit JSON instead of human-readable output")
	return listCmd
}

func newOrgChartCommand() *cobra.Command {
	var (
		opts   orgchart.Options
		asJSON bool
	)

	chartCmd := &cobra.Command{
		Use:   "chart",
		Short: "Show the reporting hierarchy",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			service, err := orgService()
			if err != nil {
				return orgFailure(cmd, asJSON, err)
			}
			snapshot, err := service.Load()
			if err != nil {
				return orgFailure(cmd, asJSON, err)
			}

			chart := orgchart.Build(snapshot, opts)
			if asJSON {
				return writeJSON(cmd, orgChartJSON(chart))
			}

			ui.NewPrinter(cmd.OutOrStdout()).OrganizationChart(orgchart.Render(chart))
			if chart.Cycle != "" {
				// A broken hierarchy is a failure, not a drawing.
				return ErrReported
			}
			return nil
		},
	}

	flags := chartCmd.Flags()
	flags.BoolVar(&opts.IncludeInactive, "include-inactive", false, "include inactive and suspended agents")
	flags.BoolVar(&opts.IncludeTerminated, "include-terminated", false, "include terminated agents")
	flags.BoolVar(&opts.ShowDepartments, "show-departments", false, "show each agent's department")
	flags.BoolVar(&asJSON, "json", false, "emit JSON instead of human-readable output")
	return chartCmd
}

func newOrgShowCommand() *cobra.Command {
	var asJSON bool

	showCmd := &cobra.Command{
		Use:   "show <agent-id-or-slug>",
		Short: "Show one AI engineer in full",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			service, err := orgService()
			if err != nil {
				return orgFailure(cmd, asJSON, err)
			}

			detail, err := service.Show(args[0])
			if err != nil {
				return orgFailure(cmd, asJSON, err)
			}

			if asJSON {
				return writeJSON(cmd, orgShowJSON(detail))
			}
			ui.NewPrinter(cmd.OutOrStdout()).AgentDetail(detail)
			return nil
		},
	}

	showCmd.Flags().BoolVar(&asJSON, "json", false, "emit JSON instead of human-readable output")
	return showCmd
}

func newOrgUpdateCommand() *cobra.Command {
	var (
		opts   organization.UpdateOptions
		asJSON bool

		name, slug, provider, department, reportsTo, mission, status string
	)

	updateCmd := &cobra.Command{
		Use:   "update <agent-id-or-slug>",
		Short: "Change an AI engineer's record",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			// Only flags the operator actually set are applied, so one change
			// never disturbs the rest of the record.
			flags := cmd.Flags()
			bindChanged(flags, "name", &name, &opts.Name)
			bindChanged(flags, "slug", &slug, &opts.Slug)
			bindChanged(flags, "provider", &provider, &opts.Provider)
			bindChanged(flags, "department", &department, &opts.Department)
			bindChanged(flags, "reports-to", &reportsTo, &opts.ReportsTo)
			bindChanged(flags, "mission", &mission, &opts.Mission)
			bindChanged(flags, "status", &status, &opts.Status)

			service, err := orgService()
			if err != nil {
				return orgFailure(cmd, asJSON, err)
			}

			result, err := service.Update(cmd.Context(), args[0], opts)
			if err != nil {
				return orgFailure(cmd, asJSON, err)
			}

			if asJSON {
				return writeJSON(cmd, orgUpdateJSON(result))
			}
			ui.NewPrinter(cmd.OutOrStdout()).AgentUpdated(result)
			return nil
		},
	}

	flags := updateCmd.Flags()
	flags.StringVar(&name, "name", "", "new display name")
	flags.StringVar(&slug, "slug", "", "new slug")
	flags.StringVar(&provider, "provider", "", "new provider")
	flags.StringVar(&department, "department", "", "new department slug")
	flags.StringVar(&reportsTo, "reports-to", "", "new manager agent id or slug")
	flags.StringVar(&mission, "mission", "", "new mission")
	flags.StringVar(&status, "status", "", "new status: active, inactive, suspended or terminated")
	flags.StringArrayVar(&opts.AddCapabilities, "add-capability", nil, "add a capability; repeatable")
	flags.StringArrayVar(&opts.RemoveCapabilities, "remove-capability", nil, "remove a capability; repeatable")
	flags.StringArrayVar(&opts.AddResponsibilities, "add-responsibility", nil, "add a responsibility; repeatable")
	flags.StringArrayVar(&opts.RemoveResponsibilities, "remove-responsibility", nil, "remove a responsibility; repeatable")
	flags.BoolVar(&opts.ClearManager, "clear-manager", false, "report to the founder directly")
	flags.BoolVar(&opts.AllowUnavailable, "allow-unavailable", false, "accept a provider that is not installed")
	flags.BoolVar(&asJSON, "json", false, "emit JSON instead of human-readable output")
	return updateCmd
}

func newOrgFireCommand() *cobra.Command {
	var (
		opts   organization.TerminateOptions
		asJSON bool
	)

	fireCmd := &cobra.Command{
		Use:   "fire <agent-id-or-slug>",
		Short: "End an AI engineer's employment",
		Long: `Fire terminates an agent's employment.

The agent's file is preserved: an organization's history is part of its value.
A manager with active reports cannot be terminated until those reports are
reassigned with --reassign-to.`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			service, err := orgService()
			if err != nil {
				return orgFailure(cmd, asJSON, err)
			}

			result, err := service.Terminate(cmd.Context(), args[0], opts)
			if err != nil {
				return orgFailure(cmd, asJSON, err)
			}

			if asJSON {
				return writeJSON(cmd, orgFireJSON(result))
			}
			ui.NewPrinter(cmd.OutOrStdout()).AgentTerminated(result)
			return nil
		},
	}

	flags := fireCmd.Flags()
	flags.StringVar(&opts.Reason, "reason", "", "why the agent is being terminated")
	flags.StringVar(&opts.ReassignTo, "reassign-to", "", "agent to take on the direct reports")
	flags.BoolVar(&opts.Force, "force", false, "terminate even with active reports, leaving them unassigned")
	flags.BoolVar(&asJSON, "json", false, "emit JSON instead of human-readable output")
	return fireCmd
}

func newOrgValidateCommand() *cobra.Command {
	var asJSON bool

	validateCmd := &cobra.Command{
		Use:   "validate",
		Short: "Check the organization is complete and consistent",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			service, err := orgService()
			if err != nil {
				return orgFailure(cmd, asJSON, err)
			}

			report := service.Validate(cmd.Context())
			if asJSON {
				if err := writeJSON(cmd, orgValidateJSON(report)); err != nil {
					return err
				}
			} else {
				ui.NewPrinter(cmd.OutOrStdout()).OrganizationValidation(report)
			}

			if !report.Valid() {
				return ErrReported
			}
			return nil
		},
	}

	validateCmd.Flags().BoolVar(&asJSON, "json", false, "emit JSON instead of human-readable output")
	return validateCmd
}

// bindChanged copies a flag value into an optional field only when the
// operator actually supplied the flag.
func bindChanged(flags *pflag.FlagSet, name string, value *string, target **string) {
	if flags.Changed(name) {
		*target = value
	}
}

// orgFailure renders a failure: structured in JSON mode, ordinary otherwise.
func orgFailure(cmd *cobra.Command, asJSON bool, err error) error {
	if !asJSON {
		return err
	}
	payload := map[string]any{
		"version": orgResultVersion,
		"status":  "error",
		"code":    organization.Code(err),
		"message": err.Error(),
	}
	if writeErr := writeJSON(cmd, payload); writeErr != nil {
		return fmt.Errorf("%w (while reporting: %w)", err, writeErr)
	}
	return ErrReported
}
