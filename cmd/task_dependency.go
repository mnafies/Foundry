package cmd

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/mnafies/foundry/internal/task"
)

func newTaskDependencyCommand() *cobra.Command {
	depCmd := &cobra.Command{
		Use:   "dependency",
		Short: "Manage task dependencies",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return cmd.Help()
		},
	}
	depCmd.AddCommand(
		newTaskDependencyAddCommand(),
		newTaskDependencyRemoveCommand(),
		newTaskDependencyListCommand(),
		newTaskDependencyGraphCommand(),
		newTaskDependencyValidateCommand(),
	)
	return depCmd
}

func newTaskDependencyAddCommand() *cobra.Command {
	var (
		dependsOn string
		asJSON    bool
	)

	addCmd := &cobra.Command{
		Use:   "add <task-id-or-slug>",
		Short: "Record that a task requires another",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			service, err := taskService()
			if err != nil {
				return taskFailure(cmd, asJSON, err)
			}
			t, err := service.AddDependency(args[0], dependsOn)
			if err != nil {
				return taskFailure(cmd, asJSON, err)
			}
			if asJSON {
				return writeJSON(cmd, taskJSON(t))
			}
			fmt.Fprintf(cmd.OutOrStdout(), "%s now requires %s\n", t.Title, dependsOn)
			return nil
		},
	}
	addCmd.Flags().StringVar(&dependsOn, "depends-on", "", "the task id or slug this one requires (required)")
	addCmd.Flags().BoolVar(&asJSON, "json", false, "emit JSON instead of human-readable output")
	return addCmd
}

func newTaskDependencyRemoveCommand() *cobra.Command {
	var (
		dependsOn string
		asJSON    bool
	)

	removeCmd := &cobra.Command{
		Use:   "remove <task-id-or-slug>",
		Short: "Remove a task dependency",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			service, err := taskService()
			if err != nil {
				return taskFailure(cmd, asJSON, err)
			}
			t, err := service.RemoveDependency(args[0], dependsOn)
			if err != nil {
				return taskFailure(cmd, asJSON, err)
			}
			if asJSON {
				return writeJSON(cmd, taskJSON(t))
			}
			fmt.Fprintf(cmd.OutOrStdout(), "%s no longer requires %s\n", t.Title, dependsOn)
			return nil
		},
	}
	removeCmd.Flags().StringVar(&dependsOn, "depends-on", "", "the dependency to remove (required)")
	removeCmd.Flags().BoolVar(&asJSON, "json", false, "emit JSON instead of human-readable output")
	return removeCmd
}

func newTaskDependencyListCommand() *cobra.Command {
	var asJSON bool

	listCmd := &cobra.Command{
		Use:   "list <task-id-or-slug>",
		Short: "List one task's dependencies and dependents",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			service, err := taskService()
			if err != nil {
				return taskFailure(cmd, asJSON, err)
			}
			t, err := service.Dependencies(args[0])
			if err != nil {
				return taskFailure(cmd, asJSON, err)
			}
			if asJSON {
				return writeJSON(cmd, taskJSON(t))
			}
			out := cmd.OutOrStdout()
			fmt.Fprintf(out, "%s requires:\n", t.Title)
			for _, id := range t.Dependencies.Requires {
				fmt.Fprintf(out, "- %s\n", id)
			}
			fmt.Fprintf(out, "%s blocks:\n", t.Title)
			for _, id := range t.Dependencies.Blocks {
				fmt.Fprintf(out, "- %s\n", id)
			}
			return nil
		},
	}
	listCmd.Flags().BoolVar(&asJSON, "json", false, "emit JSON instead of human-readable output")
	return listCmd
}

func newTaskDependencyGraphCommand() *cobra.Command {
	var asJSON bool

	graphCmd := &cobra.Command{
		Use:   "graph",
		Short: "Show the whole dependency graph",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			service, err := taskService()
			if err != nil {
				return taskFailure(cmd, asJSON, err)
			}
			graph, err := service.BuildGraph()
			if err != nil {
				return taskFailure(cmd, asJSON, err)
			}
			if asJSON {
				return writeJSON(cmd, taskGraphJSON(graph))
			}
			printTaskGraph(cmd, graph)
			if graph.Cycle != "" {
				return ErrReported
			}
			return nil
		},
	}
	graphCmd.Flags().BoolVar(&asJSON, "json", false, "emit JSON instead of human-readable output")
	return graphCmd
}

func newTaskDependencyValidateCommand() *cobra.Command {
	var asJSON bool

	validateCmd := &cobra.Command{
		Use:   "validate",
		Short: "Check the dependency graph for cycles and dangling references",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			service, err := taskService()
			if err != nil {
				return taskFailure(cmd, asJSON, err)
			}
			err = service.ValidateDependencies()
			ok := err == nil
			if asJSON {
				payload := map[string]any{"version": taskResultVersion, "status": statusFor(ok), "valid": ok}
				if err != nil {
					payload["message"] = err.Error()
				}
				if writeErr := writeJSON(cmd, payload); writeErr != nil {
					return writeErr
				}
			} else if ok {
				fmt.Fprintln(cmd.OutOrStdout(), "Dependencies Valid")
			} else {
				fmt.Fprintln(cmd.OutOrStdout(), err.Error())
			}
			if !ok {
				return ErrReported
			}
			return nil
		},
	}
	validateCmd.Flags().BoolVar(&asJSON, "json", false, "emit JSON instead of human-readable output")
	return validateCmd
}

func printTaskGraph(cmd *cobra.Command, graph task.Graph) {
	out := cmd.OutOrStdout()
	if graph.Cycle != "" {
		fmt.Fprintf(out, "Dependency cycle detected: %s\n", graph.Cycle)
		return
	}

	// renderChildren prints node's children at the given prefix, connecting
	// each with the box-drawing characters a dependency tree traditionally
	// uses. The root itself is printed bare, by the caller, before this is
	// ever invoked — this only ever indents.
	var renderChildren func(children []task.GraphNode, prefix string)
	renderChildren = func(children []task.GraphNode, prefix string) {
		for i, child := range children {
			last := i == len(children)-1
			connector := "├── "
			nextPrefix := prefix + "│   "
			if last {
				connector = "└── "
				nextPrefix = prefix + "    "
			}
			fmt.Fprintf(out, "%s%s%s\n", prefix, connector, child.Title)
			renderChildren(child.Children, nextPrefix)
		}
	}

	for _, root := range graph.Roots {
		fmt.Fprintln(out, root.Title)
		renderChildren(root.Children, "")
	}
}
