package cmd

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/mnafies/foundry/internal/goal"
	"github.com/mnafies/foundry/internal/project"
	"github.com/mnafies/foundry/internal/task"
)

// goalResultVersion is the schema version of the goal commands' JSON output.
const goalResultVersion = 1

func newGoalCommand() *cobra.Command {
	goalCmd := &cobra.Command{
		Use:   "goal",
		Short: "Manage the project's strategic goals",
		Long: `A goal is a strategic outcome tasks exist to serve.

Goals live in .foundry/work/goals/ and are an optional extension of the
runtime: a project without one works exactly as before. Work management
initializes itself on the first "foundry goal create" or "foundry task
create" — there is no separate init step.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return cmd.Help()
		},
	}

	goalCmd.AddCommand(
		newGoalCreateCommand(),
		newGoalListCommand(),
		newGoalShowCommand(),
		newGoalUpdateCommand(),
		newGoalCloseCommand(),
		newGoalValidateCommand(),
	)
	return goalCmd
}

// goalService builds the goal service for the project containing the working
// directory.
func goalService() (*goal.Service, error) {
	root, err := project.DiscoverFromWD()
	if err != nil {
		return nil, err
	}
	return goal.NewService(root, goal.Options{}), nil
}

// taskServiceForGoal builds a task service against the same root, used only
// to count a goal's unfinished tasks when closing it.
func taskServiceForGoal() (*task.Service, error) {
	root, err := project.DiscoverFromWD()
	if err != nil {
		return nil, err
	}
	return task.NewService(root, task.Options{}), nil
}

func newGoalCreateCommand() *cobra.Command {
	var (
		opts   goal.CreateOptions
		asJSON bool
	)

	createCmd := &cobra.Command{
		Use:   "create",
		Short: "Create a new strategic goal",
		Example: `  foundry goal create --title "Build SecureLens MVP" \
    --description "Deliver the first usable SecureLens security scanning workflow."`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			service, err := goalService()
			if err != nil {
				return goalFailure(cmd, asJSON, err)
			}
			result, err := service.Create(opts)
			if err != nil {
				return goalFailure(cmd, asJSON, err)
			}
			if asJSON {
				return writeJSON(cmd, goalCreateJSON(result))
			}
			printGoalCreated(cmd, result)
			return nil
		},
	}

	flags := createCmd.Flags()
	flags.StringVar(&opts.Title, "title", "", "goal title (required)")
	flags.StringVar(&opts.Slug, "slug", "", "goal slug (default: derived from the title)")
	flags.StringVar(&opts.Description, "description", "", "goal description")
	flags.StringVar(&opts.Priority, "priority", "", "priority: low, medium, high or critical")
	flags.StringVar(&opts.OwnerAgent, "owner-agent", "", "owner agent id or slug")
	flags.StringVar(&opts.Milestone, "milestone", "", "milestone (default: the project's current milestone)")
	flags.IntVar(&opts.Sprint, "sprint", 0, "sprint (default: the project's current sprint)")
	flags.StringVar(&opts.TargetDate, "target-date", "", "target date, YYYY-MM-DD")
	flags.StringArrayVar(&opts.SuccessCriteria, "success-criterion", nil, "a success criterion; repeatable")
	flags.StringArrayVar(&opts.Labels, "label", nil, "a label; repeatable")
	flags.BoolVar(&opts.Draft, "draft", false, "create as draft instead of active")
	flags.BoolVar(&asJSON, "json", false, "emit JSON instead of human-readable output")
	return createCmd
}

func newGoalListCommand() *cobra.Command {
	var (
		filter goal.Filter
		asJSON bool
	)

	listCmd := &cobra.Command{
		Use:   "list",
		Short: "List strategic goals",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			service, err := goalService()
			if err != nil {
				return goalFailure(cmd, asJSON, err)
			}
			goals, err := service.List(filter)
			if err != nil {
				return goalFailure(cmd, asJSON, err)
			}

			taskSvc, err := taskServiceForGoal()
			if err != nil {
				return goalFailure(cmd, asJSON, err)
			}

			if asJSON {
				return writeJSON(cmd, goalListJSON(goals, taskSvc))
			}
			printGoalList(cmd, goals, taskSvc)
			return nil
		},
	}

	flags := listCmd.Flags()
	flags.StringVar(&filter.Status, "status", "", "limit to a lifecycle status")
	flags.StringVar(&filter.Priority, "priority", "", "limit to a priority")
	flags.StringVar(&filter.Milestone, "milestone", "", "limit to a milestone")
	flags.StringVar(&filter.Owner, "owner", "", "limit to an owner agent id")
	flags.StringVar(&filter.Label, "label", "", "limit to a label")
	flags.BoolVar(&asJSON, "json", false, "emit JSON instead of human-readable output")
	return listCmd
}

func newGoalShowCommand() *cobra.Command {
	var asJSON bool

	showCmd := &cobra.Command{
		Use:   "show <goal-id-or-slug>",
		Short: "Show one goal in full",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			service, err := goalService()
			if err != nil {
				return goalFailure(cmd, asJSON, err)
			}
			g, err := service.Show(args[0])
			if err != nil {
				return goalFailure(cmd, asJSON, err)
			}
			taskSvc, err := taskServiceForGoal()
			if err != nil {
				return goalFailure(cmd, asJSON, err)
			}
			tasks, err := taskSvc.Repository().ByGoal(g.ID)
			if err != nil {
				return goalFailure(cmd, asJSON, err)
			}

			if asJSON {
				return writeJSON(cmd, goalShowJSON(g, tasks))
			}
			printGoalDetail(cmd, g, tasks)
			return nil
		},
	}
	showCmd.Flags().BoolVar(&asJSON, "json", false, "emit JSON instead of human-readable output")
	return showCmd
}

func newGoalUpdateCommand() *cobra.Command {
	var (
		opts   goal.UpdateOptions
		asJSON bool

		title, slug, description, priority, ownerAgent, milestone, targetDate, status string
		sprint                                                                        int
	)

	updateCmd := &cobra.Command{
		Use:   "update <goal-id-or-slug>",
		Short: "Change a goal's record",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			flags := cmd.Flags()
			bindChanged(flags, "title", &title, &opts.Title)
			bindChanged(flags, "slug", &slug, &opts.Slug)
			bindChanged(flags, "description", &description, &opts.Description)
			bindChanged(flags, "priority", &priority, &opts.Priority)
			bindChanged(flags, "owner-agent", &ownerAgent, &opts.OwnerAgent)
			bindChanged(flags, "milestone", &milestone, &opts.Milestone)
			bindChanged(flags, "target-date", &targetDate, &opts.TargetDate)
			bindChanged(flags, "status", &status, &opts.Status)
			if flags.Changed("sprint") {
				opts.Sprint = &sprint
			}

			service, err := goalService()
			if err != nil {
				return goalFailure(cmd, asJSON, err)
			}
			result, err := service.Update(args[0], opts)
			if err != nil {
				return goalFailure(cmd, asJSON, err)
			}
			if asJSON {
				return writeJSON(cmd, goalUpdateJSON(result))
			}
			printGoalUpdated(cmd, result)
			return nil
		},
	}

	flags := updateCmd.Flags()
	flags.StringVar(&title, "title", "", "new title")
	flags.StringVar(&slug, "slug", "", "new slug")
	flags.StringVar(&description, "description", "", "new description")
	flags.StringVar(&priority, "priority", "", "new priority")
	flags.StringVar(&ownerAgent, "owner-agent", "", "new owner agent id or slug")
	flags.BoolVar(&opts.ClearOwner, "clear-owner", false, "revert to human ownership")
	flags.StringVar(&milestone, "milestone", "", "new milestone")
	flags.IntVar(&sprint, "sprint", 0, "new sprint")
	flags.StringVar(&targetDate, "target-date", "", "new target date, YYYY-MM-DD")
	flags.BoolVar(&opts.ClearTargetDate, "clear-target-date", false, "remove the target date")
	flags.StringVar(&status, "status", "", "new lifecycle status")
	flags.StringArrayVar(&opts.AddSuccessCriteria, "add-success-criterion", nil, "add a success criterion; repeatable")
	flags.StringArrayVar(&opts.RemoveSuccessCriteria, "remove-success-criterion", nil, "remove a success criterion; repeatable")
	flags.StringArrayVar(&opts.AddLabels, "add-label", nil, "add a label; repeatable")
	flags.StringArrayVar(&opts.RemoveLabels, "remove-label", nil, "remove a label; repeatable")
	flags.BoolVar(&asJSON, "json", false, "emit JSON instead of human-readable output")
	return updateCmd
}

func newGoalCloseCommand() *cobra.Command {
	var (
		opts   goal.CloseOptions
		status string
		asJSON bool
	)

	closeCmd := &cobra.Command{
		Use:   "close <goal-id-or-slug>",
		Short: "Close a goal as achieved or cancelled",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if status != "" {
				opts.Status = goal.Status(status)
			}

			service, err := goalService()
			if err != nil {
				return goalFailure(cmd, asJSON, err)
			}
			taskSvc, err := taskServiceForGoal()
			if err != nil {
				return goalFailure(cmd, asJSON, err)
			}

			result, err := service.Close(args[0], opts, taskSvc.CountUnfinished)
			if err != nil {
				return goalFailure(cmd, asJSON, err)
			}
			if asJSON {
				return writeJSON(cmd, goalCloseJSON(result))
			}
			printGoalClosed(cmd, result)
			return nil
		},
	}

	flags := closeCmd.Flags()
	flags.StringVar(&status, "status", "", "achieved or cancelled (default achieved)")
	flags.StringVar(&opts.Reason, "reason", "", "why the goal is being closed")
	flags.BoolVar(&opts.Force, "force", false, "close even with unfinished tasks")
	flags.BoolVar(&asJSON, "json", false, "emit JSON instead of human-readable output")
	return closeCmd
}

func newGoalValidateCommand() *cobra.Command {
	var asJSON bool

	validateCmd := &cobra.Command{
		Use:   "validate",
		Short: "Check the goal store is complete and consistent",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			service, err := goalService()
			if err != nil {
				return goalFailure(cmd, asJSON, err)
			}
			report := service.Validate()

			if asJSON {
				if err := writeJSON(cmd, goalValidateJSON(report)); err != nil {
					return err
				}
			} else {
				printGoalValidation(cmd, report)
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

// goalFailure renders a failure: structured in JSON mode, ordinary otherwise.
func goalFailure(cmd *cobra.Command, asJSON bool, err error) error {
	if !asJSON {
		return err
	}
	payload := map[string]any{
		"version": goalResultVersion,
		"status":  "error",
		"code":    goal.Code(err),
		"message": err.Error(),
	}
	if writeErr := writeJSON(cmd, payload); writeErr != nil {
		return fmt.Errorf("%w (while reporting: %w)", err, writeErr)
	}
	return ErrReported
}
