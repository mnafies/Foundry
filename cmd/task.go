package cmd

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/mnafies/foundry/internal/delivery"
	"github.com/mnafies/foundry/internal/project"
	"github.com/mnafies/foundry/internal/run"
	"github.com/mnafies/foundry/internal/task"
)

// taskResultVersion is the schema version of the task commands' JSON output.
const taskResultVersion = 1

func newTaskCommand() *cobra.Command {
	taskCmd := &cobra.Command{
		Use:   "task",
		Short: "Manage the project's tasks",
		Long: `A task is an actionable unit of work: what needs doing, who is doing it,
what it depends on, and what proves it is done.

Tasks live in .foundry/work/tasks/ and are an optional extension of the
runtime. Foundry does not invoke AI providers or execute tasks itself in this
release — it establishes and maintains the work structure.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return cmd.Help()
		},
	}

	taskCmd.AddCommand(
		newTaskCreateCommand(),
		newTaskListCommand(),
		newTaskShowCommand(),
		newTaskUpdateCommand(),
		newTaskAssignCommand(),
		newTaskUnassignCommand(),
		newTaskStartCommand(),
		newTaskBlockCommand(),
		newTaskUnblockCommand(),
		newTaskCompleteCommand(),
		newTaskCancelCommand(),
		newTaskDependencyCommand(),
		newTaskReviewCommand(),
		newTaskValidateCommand(),
	)
	return taskCmd
}

// taskService builds the task service for the project containing the working
// directory.
func taskService() (*task.Service, error) {
	root, err := project.DiscoverFromWD()
	if err != nil {
		return nil, err
	}
	return task.NewService(root, task.Options{}), nil
}

func newTaskCreateCommand() *cobra.Command {
	var (
		opts   task.CreateOptions
		asJSON bool
	)

	createCmd := &cobra.Command{
		Use:   "create",
		Short: "Create a new task",
		Example: `  foundry task create --goal build-securelens-mvp \
    --title "Implement repository scanning API" --type feature`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			service, err := taskService()
			if err != nil {
				return taskFailure(cmd, asJSON, err)
			}
			result, err := service.Create(opts)
			if err != nil {
				return taskFailure(cmd, asJSON, err)
			}
			if asJSON {
				return writeJSON(cmd, taskCreateJSON(result))
			}
			printTaskCreated(cmd, result)
			return nil
		},
	}

	flags := createCmd.Flags()
	flags.StringVar(&opts.Title, "title", "", "task title (required)")
	flags.StringVar(&opts.Slug, "slug", "", "task slug (default: derived from the title)")
	flags.StringVar(&opts.Goal, "goal", "", "goal id or slug this task belongs to")
	flags.StringVar(&opts.Description, "description", "", "task description")
	flags.StringVar(&opts.Type, "type", "", "task type (default: feature)")
	flags.StringVar(&opts.Status, "status", "", "initial status (default: ready, or assigned when an assignee is given)")
	flags.StringVar(&opts.Priority, "priority", "", "priority: low, medium, high or critical")
	flags.StringVar(&opts.Department, "department", "", "department slug")
	flags.StringArrayVar(&opts.Assignees, "assignee", nil, "an assignee agent id or slug; repeatable")
	flags.StringArrayVar(&opts.DependsOn, "depends-on", nil, "a task this one requires; repeatable")
	flags.StringArrayVar(&opts.AcceptanceCriteria, "acceptance-criterion", nil, "an acceptance criterion; repeatable")
	flags.StringVar(&opts.Reviewer, "reviewer", "", "reviewer agent id or slug")
	flags.BoolVar(&opts.NoReview, "no-review", false, "this task does not require review")
	flags.StringVar(&opts.Complexity, "complexity", "", "estimated complexity: low, medium or high")
	flags.StringVar(&opts.Risk, "risk", "", "risk level: low, medium or high")
	flags.StringVar(&opts.Provider, "provider", "", "preferred provider")
	flags.BoolVar(&opts.Parallelizable, "parallelizable", false, "this task can run alongside others in its wave")
	flags.StringArrayVar(&opts.Labels, "label", nil, "a label; repeatable")
	flags.BoolVar(&asJSON, "json", false, "emit JSON instead of human-readable output")
	return createCmd
}

func newTaskListCommand() *cobra.Command {
	var (
		filter task.Filter
		asJSON bool
	)

	listCmd := &cobra.Command{
		Use:   "list",
		Short: "List tasks",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			service, err := taskService()
			if err != nil {
				return taskFailure(cmd, asJSON, err)
			}
			tasks, err := service.List(filter)
			if err != nil {
				return taskFailure(cmd, asJSON, err)
			}
			if asJSON {
				return writeJSON(cmd, taskListJSON(tasks))
			}
			printTaskList(cmd, tasks)
			return nil
		},
	}

	flags := listCmd.Flags()
	flags.StringVar(&filter.Goal, "goal", "", "limit to a goal id")
	flags.StringVar(&filter.Status, "status", "", "limit to a lifecycle status")
	flags.StringVar(&filter.Type, "type", "", "limit to a task type")
	flags.StringVar(&filter.Priority, "priority", "", "limit to a priority")
	flags.StringVar(&filter.Department, "department", "", "limit to a department")
	flags.StringVar(&filter.Assignee, "assignee", "", "limit to an assignee agent id")
	flags.BoolVar(&filter.Unassigned, "unassigned", false, "limit to unassigned tasks")
	flags.BoolVar(&filter.Blocked, "blocked", false, "limit to blocked tasks")
	flags.BoolVar(&filter.Ready, "ready", false, "limit to tasks ready to start")
	flags.StringVar(&filter.Label, "label", "", "limit to a label")
	flags.BoolVar(&asJSON, "json", false, "emit JSON instead of human-readable output")
	return listCmd
}

func newTaskShowCommand() *cobra.Command {
	var asJSON bool

	showCmd := &cobra.Command{
		Use:   "show <task-id-or-slug>",
		Short: "Show one task in full",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			service, err := taskService()
			if err != nil {
				return taskFailure(cmd, asJSON, err)
			}
			result, err := service.Show(args[0])
			if err != nil {
				return taskFailure(cmd, asJSON, err)
			}
			runs := taskRuns(result.Task.ID)
			deliveries := taskDeliveries(result.Task.ID)
			if asJSON {
				return writeJSON(cmd, taskShowJSON(result, runs, deliveries))
			}
			printTaskDetail(cmd, result, runs, deliveries)
			return nil
		},
	}
	showCmd.Flags().BoolVar(&asJSON, "json", false, "emit JSON instead of human-readable output")
	return showCmd
}

func newTaskUpdateCommand() *cobra.Command {
	var (
		opts   task.UpdateOptions
		asJSON bool

		title, slug, goal, description, taskType, priority, department, status, reviewer, complexity, risk, provider string
	)

	updateCmd := &cobra.Command{
		Use:   "update <task-id-or-slug>",
		Short: "Change a task's record",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			flags := cmd.Flags()
			bindChanged(flags, "title", &title, &opts.Title)
			bindChanged(flags, "slug", &slug, &opts.Slug)
			bindChanged(flags, "goal", &goal, &opts.Goal)
			bindChanged(flags, "description", &description, &opts.Description)
			bindChanged(flags, "type", &taskType, &opts.Type)
			bindChanged(flags, "priority", &priority, &opts.Priority)
			bindChanged(flags, "department", &department, &opts.Department)
			bindChanged(flags, "status", &status, &opts.Status)
			bindChanged(flags, "reviewer", &reviewer, &opts.Reviewer)
			bindChanged(flags, "complexity", &complexity, &opts.Complexity)
			bindChanged(flags, "risk", &risk, &opts.Risk)
			bindChanged(flags, "provider", &provider, &opts.Provider)

			service, err := taskService()
			if err != nil {
				return taskFailure(cmd, asJSON, err)
			}
			result, err := service.Update(args[0], opts)
			if err != nil {
				return taskFailure(cmd, asJSON, err)
			}
			if asJSON {
				return writeJSON(cmd, taskUpdateJSON(result))
			}
			printTaskUpdated(cmd, result)
			return nil
		},
	}

	flags := updateCmd.Flags()
	flags.StringVar(&title, "title", "", "new title")
	flags.StringVar(&slug, "slug", "", "new slug")
	flags.StringVar(&goal, "goal", "", "new goal id or slug")
	flags.BoolVar(&opts.ClearGoal, "clear-goal", false, "detach from its goal")
	flags.StringVar(&description, "description", "", "new description")
	flags.StringVar(&taskType, "type", "", "new task type")
	flags.StringVar(&priority, "priority", "", "new priority")
	flags.StringVar(&department, "department", "", "new department")
	flags.BoolVar(&opts.ClearDepartment, "clear-department", false, "remove the department")
	flags.StringVar(&status, "status", "", "new lifecycle status")
	flags.StringArrayVar(&opts.AddAcceptanceCriteria, "add-acceptance-criterion", nil, "add an acceptance criterion; repeatable")
	flags.StringArrayVar(&opts.RemoveAcceptanceCriteria, "remove-acceptance-criterion", nil, "remove an acceptance criterion; repeatable")
	flags.StringVar(&reviewer, "reviewer", "", "new reviewer agent id or slug")
	flags.BoolVar(&opts.ClearReviewer, "clear-reviewer", false, "remove the reviewer")
	flags.BoolVar(&opts.RequireReview, "require-review", false, "this task requires review")
	flags.BoolVar(&opts.NoReview, "no-review", false, "this task does not require review")
	flags.StringVar(&complexity, "complexity", "", "new estimated complexity")
	flags.StringVar(&risk, "risk", "", "new risk level")
	flags.StringVar(&provider, "provider", "", "new preferred provider")
	flags.BoolVar(&opts.Parallelizable, "parallelizable", false, "mark parallelizable")
	flags.BoolVar(&opts.NotParallelizable, "not-parallelizable", false, "mark not parallelizable")
	flags.StringArrayVar(&opts.AddLabels, "add-label", nil, "add a label; repeatable")
	flags.StringArrayVar(&opts.RemoveLabels, "remove-label", nil, "remove a label; repeatable")
	flags.BoolVar(&asJSON, "json", false, "emit JSON instead of human-readable output")
	return updateCmd
}

func newTaskAssignCommand() *cobra.Command {
	var (
		opts   task.AssignOptions
		asJSON bool
	)

	assignCmd := &cobra.Command{
		Use:   "assign <task-id-or-slug>",
		Short: "Assign one or more agents to a task",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			service, err := taskService()
			if err != nil {
				return taskFailure(cmd, asJSON, err)
			}
			result, err := service.Assign(args[0], opts)
			if err != nil {
				return taskFailure(cmd, asJSON, err)
			}
			if asJSON {
				return writeJSON(cmd, taskAssignJSON(result))
			}
			printTaskAssigned(cmd, result)
			return nil
		},
	}

	flags := assignCmd.Flags()
	flags.StringArrayVar(&opts.Agents, "agent", nil, "an assignee agent id or slug; repeatable")
	flags.BoolVar(&opts.Replace, "replace", false, "replace the existing assignees")
	flags.StringVar(&opts.Reviewer, "reviewer", "", "reviewer agent id or slug")
	flags.BoolVar(&asJSON, "json", false, "emit JSON instead of human-readable output")
	return assignCmd
}

func newTaskUnassignCommand() *cobra.Command {
	var (
		opts   task.UnassignOptions
		asJSON bool
	)

	unassignCmd := &cobra.Command{
		Use:   "unassign <task-id-or-slug>",
		Short: "Remove one or every assignee from a task",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			service, err := taskService()
			if err != nil {
				return taskFailure(cmd, asJSON, err)
			}
			result, err := service.Unassign(args[0], opts)
			if err != nil {
				return taskFailure(cmd, asJSON, err)
			}
			if asJSON {
				return writeJSON(cmd, taskUnassignJSON(result))
			}
			printTaskUnassigned(cmd, result)
			return nil
		},
	}

	flags := unassignCmd.Flags()
	flags.StringVar(&opts.Agent, "agent", "", "the assignee to remove")
	flags.BoolVar(&opts.All, "all", false, "remove every assignee")
	flags.BoolVar(&opts.Force, "force", false, "allow removing the last assignee from an in-progress task")
	flags.BoolVar(&asJSON, "json", false, "emit JSON instead of human-readable output")
	return unassignCmd
}

func newTaskStartCommand() *cobra.Command {
	var (
		opts   task.StartOptions
		asJSON bool
	)

	startCmd := &cobra.Command{
		Use:   "start <task-id-or-slug>",
		Short: "Begin work on a task",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			service, err := taskService()
			if err != nil {
				return taskFailure(cmd, asJSON, err)
			}
			result, err := service.Start(args[0], opts)
			if err != nil {
				return taskFailure(cmd, asJSON, err)
			}
			if asJSON {
				return writeJSON(cmd, taskStartJSON(result))
			}
			printTaskStarted(cmd, result)
			return nil
		},
	}

	flags := startCmd.Flags()
	flags.StringVar(&opts.Agent, "agent", "", "confirm the acting agent is assigned")
	flags.BoolVar(&opts.Force, "force", false, "start despite incomplete dependencies or a missing assignee")
	flags.BoolVar(&asJSON, "json", false, "emit JSON instead of human-readable output")
	return startCmd
}

func newTaskBlockCommand() *cobra.Command {
	var (
		opts   task.BlockOptions
		asJSON bool
	)

	blockCmd := &cobra.Command{
		Use:   "block <task-id-or-slug>",
		Short: "Mark a task blocked",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			service, err := taskService()
			if err != nil {
				return taskFailure(cmd, asJSON, err)
			}
			t, err := service.Block(args[0], opts)
			if err != nil {
				return taskFailure(cmd, asJSON, err)
			}
			if asJSON {
				return writeJSON(cmd, taskJSON(t))
			}
			fmt.Fprintf(cmd.OutOrStdout(), "%s blocked: %s\n", t.Title, t.Blocker.Reason)
			return nil
		},
	}

	blockCmd.Flags().StringVar(&opts.Reason, "reason", "", "why the task is blocked (required)")
	blockCmd.Flags().BoolVar(&asJSON, "json", false, "emit JSON instead of human-readable output")
	return blockCmd
}

func newTaskUnblockCommand() *cobra.Command {
	var (
		status string
		asJSON bool
	)

	unblockCmd := &cobra.Command{
		Use:   "unblock <task-id-or-slug>",
		Short: "Resume a blocked task",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			service, err := taskService()
			if err != nil {
				return taskFailure(cmd, asJSON, err)
			}
			opts := task.UnblockOptions{}
			if status != "" {
				opts.Status = task.Status(status)
			}
			t, err := service.Unblock(args[0], opts)
			if err != nil {
				return taskFailure(cmd, asJSON, err)
			}
			if asJSON {
				return writeJSON(cmd, taskJSON(t))
			}
			fmt.Fprintf(cmd.OutOrStdout(), "%s is now %s\n", t.Title, t.Status)
			return nil
		},
	}

	unblockCmd.Flags().StringVar(&status, "status", "", "assigned or in_progress (default in_progress)")
	unblockCmd.Flags().BoolVar(&asJSON, "json", false, "emit JSON instead of human-readable output")
	return unblockCmd
}

func newTaskCompleteCommand() *cobra.Command {
	var (
		opts   task.CompleteOptions
		asJSON bool
	)

	completeCmd := &cobra.Command{
		Use:   "complete <task-id-or-slug>",
		Short: "Mark a task done",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			service, err := taskService()
			if err != nil {
				return taskFailure(cmd, asJSON, err)
			}
			result, err := service.Complete(args[0], opts)
			if err != nil {
				return taskFailure(cmd, asJSON, err)
			}
			if asJSON {
				return writeJSON(cmd, taskCompleteJSON(result))
			}
			printTaskCompleted(cmd, result)
			return nil
		},
	}

	flags := completeCmd.Flags()
	flags.StringVar(&opts.Summary, "summary", "", "completion summary (required)")
	flags.StringArrayVar(&opts.Evidence, "evidence", nil, "evidence entry; repeatable")
	flags.StringVar(&opts.CompletedBy, "completed-by", "", "who completed it")
	flags.BoolVar(&opts.Accept, "accept", false, "confirm all acceptance criteria are met")
	flags.BoolVar(&opts.Force, "force", false, "complete despite policy checks, recording a warning")
	flags.BoolVar(&asJSON, "json", false, "emit JSON instead of human-readable output")
	return completeCmd
}

func newTaskCancelCommand() *cobra.Command {
	var (
		opts   task.CancelOptions
		asJSON bool
	)

	cancelCmd := &cobra.Command{
		Use:   "cancel <task-id-or-slug>",
		Short: "Cancel a task",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			service, err := taskService()
			if err != nil {
				return taskFailure(cmd, asJSON, err)
			}
			resolved, err := service.Show(args[0])
			if err != nil {
				return taskFailure(cmd, asJSON, err)
			}
			if !opts.Force {
				for _, r := range taskRuns(resolved.Task.ID) {
					if r.Status.Active() {
						return taskFailure(cmd, asJSON, fmt.Errorf(
							"%w: task %s has an active run (%s); stop it or pass --force",
							task.ErrInvalidTransition, resolved.Task.ID, r.ID))
					}
				}
			}
			result, err := service.Cancel(args[0], opts)
			if err != nil {
				return taskFailure(cmd, asJSON, err)
			}
			if asJSON {
				return writeJSON(cmd, taskCancelJSON(result))
			}
			printTaskCancelled(cmd, result)
			return nil
		},
	}

	flags := cancelCmd.Flags()
	flags.StringVar(&opts.Reason, "reason", "", "why the task is being cancelled")
	flags.BoolVar(&opts.Force, "force", false, "cancel despite active dependents, blocking them instead")
	flags.BoolVar(&asJSON, "json", false, "emit JSON instead of human-readable output")
	return cancelCmd
}

func newTaskValidateCommand() *cobra.Command {
	var asJSON bool

	validateCmd := &cobra.Command{
		Use:   "validate",
		Short: "Check the task store is complete and consistent",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			service, err := taskService()
			if err != nil {
				return taskFailure(cmd, asJSON, err)
			}
			report := service.Validate()
			if asJSON {
				if err := writeJSON(cmd, taskValidateJSON(report)); err != nil {
					return err
				}
			} else {
				printTaskValidation(cmd, report)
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

// taskRuns looks up a task's controlled-execution runs for "task show". It
// degrades to nil on any error: an absent or unreadable run store must never
// break showing the task itself, since runs are an optional extension.
func taskRuns(taskID string) []run.Run {
	root, err := project.DiscoverFromWD()
	if err != nil {
		return nil
	}
	service := run.NewService(root, run.Options{})
	initialized, err := service.Initialized()
	if err != nil || !initialized {
		return nil
	}
	runs, err := service.List(run.ListFilter{TaskID: taskID})
	if err != nil {
		return nil
	}
	return runs
}

// taskDeliveries looks up a task's reviewed deliveries for "task show". It
// degrades to nil on any error: an absent or unreadable delivery store must
// never break showing the task itself, since delivery is an optional
// extension, and delivery data is never the task's own source of truth —
// this only derives a display from the delivery index.
func taskDeliveries(taskID string) []delivery.Delivery {
	root, err := project.DiscoverFromWD()
	if err != nil {
		return nil
	}
	service := delivery.NewService(root, delivery.Options{})
	initialized, err := service.Initialized()
	if err != nil || !initialized {
		return nil
	}
	deliveries, err := service.List(delivery.ListFilter{TaskID: taskID})
	if err != nil {
		return nil
	}
	return deliveries
}

// taskFailure renders a failure: structured in JSON mode, ordinary otherwise.
func taskFailure(cmd *cobra.Command, asJSON bool, err error) error {
	if !asJSON {
		return err
	}
	payload := map[string]any{
		"version": taskResultVersion,
		"status":  "error",
		"code":    task.Code(err),
		"message": err.Error(),
	}
	if writeErr := writeJSON(cmd, payload); writeErr != nil {
		return fmt.Errorf("%w (while reporting: %w)", err, writeErr)
	}
	return ErrReported
}
