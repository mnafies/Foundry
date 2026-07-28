package cmd

import (
	"encoding/json"

	"github.com/spf13/cobra"

	"github.com/mnafies/foundry/internal/memory"
	"github.com/mnafies/foundry/internal/runtime"
	"github.com/mnafies/foundry/internal/ui"
)

func newMemoryCommand() *cobra.Command {
	memoryCmd := &cobra.Command{
		Use:   "memory",
		Short: "Record and read durable project memory",
		Long: `Memory is what survives the end of an AI session: the decisions taken, the
facts established and the lessons learned, stored with the project.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return cmd.Help()
		},
	}
	memoryCmd.AddCommand(newMemoryAddCommand(), newMemoryListCommand())
	return memoryCmd
}

func newMemoryAddCommand() *cobra.Command {
	var (
		title   string
		content string
		tags    []string
		source  string
	)

	addCmd := &cobra.Command{
		Use:   "add <decision|fact|lesson>",
		Short: "Remember something about this project",
		Example: `  foundry memory add decision \
    --title "Use YAML for v0.1 state" \
    --content "Project-local YAML is the source of truth for the v0.1 runtime." \
    --tag architecture --tag runtime`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			category, err := memory.ParseCategory(args[0])
			if err != nil {
				return err
			}

			rt, err := runtime.OpenFromWD(runtime.LoadOptions{})
			if err != nil {
				return err
			}

			entry, err := rt.Memory.Add(category, memory.Input{
				Title:   title,
				Content: content,
				Tags:    tags,
				Source:  source,
			})
			if err != nil {
				return err
			}

			ui.NewPrinter(cmd.OutOrStdout()).MemoryAdded(entry)
			return nil
		},
	}

	addCmd.Flags().StringVar(&title, "title", "", "short summary of the entry (required)")
	addCmd.Flags().StringVar(&content, "content", "", "the entry itself (required)")
	addCmd.Flags().StringArrayVar(&tags, "tag", nil, "tag for retrieval; repeatable")
	addCmd.Flags().StringVar(&source, "source", memory.SourceHuman, "who produced this entry")
	_ = addCmd.MarkFlagRequired("title")
	_ = addCmd.MarkFlagRequired("content")
	return addCmd
}

func newMemoryListCommand() *cobra.Command {
	var (
		category string
		tag      string
		asJSON   bool
	)

	listCmd := &cobra.Command{
		Use:   "list",
		Short: "List project memory, newest first",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			filter := memory.Filter{Tag: tag}
			if category != "" {
				parsed, err := memory.ParseCategory(category)
				if err != nil {
					return err
				}
				filter.Category = parsed
			}

			rt, err := runtime.OpenFromWD(runtime.LoadOptions{})
			if err != nil {
				return err
			}
			entries, err := rt.Memory.List(filter)
			if err != nil {
				return err
			}

			if asJSON {
				return writeJSON(cmd, entries)
			}
			ui.NewPrinter(cmd.OutOrStdout()).MemoryEntries(entries)
			return nil
		},
	}

	listCmd.Flags().StringVar(&category, "category", "", "limit to decision, fact or lesson")
	listCmd.Flags().StringVar(&tag, "tag", "", "limit to entries carrying this tag")
	listCmd.Flags().BoolVar(&asJSON, "json", false, "emit JSON instead of human-readable output")
	return listCmd
}

// writeJSON emits a value as indented JSON and nothing else, so machine
// consumers never have to strip decoration.
func writeJSON(cmd *cobra.Command, v any) error {
	encoder := json.NewEncoder(cmd.OutOrStdout())
	encoder.SetIndent("", "  ")
	return encoder.Encode(v)
}
