package cmd

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/spf13/cobra"

	"github.com/mnafies/foundry/internal/project"
	"github.com/mnafies/foundry/internal/resume"
	"github.com/mnafies/foundry/internal/runtime"
	"github.com/mnafies/foundry/internal/storage"
)

func newResumeCommand() *cobra.Command {
	var (
		format string
		output string
		force  bool
	)

	resumeCmd := &cobra.Command{
		Use:   "resume",
		Short: "Generate a briefing that orients a new AI session",
		Long: `Resume assembles project identity, state, Git status, memory, operating rules
and available engines into a single briefing, so an AI engineer can start work
without reading the whole repository.

Formats: terminal (default), markdown, json.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			selected, err := resume.ParseFormat(format)
			if err != nil {
				return err
			}

			root, err := project.DiscoverFromWD()
			if err != nil {
				return err
			}
			rt, err := runtime.Open(root, runtime.LoadOptions{})
			if err != nil {
				return err
			}

			validation := runtime.ValidateRuntime(root)
			briefing, err := resume.Build(cmd.Context(), rt, validation, resume.Options{})
			if err != nil {
				return err
			}

			rendered, err := resume.Render(briefing, selected)
			if err != nil {
				return err
			}

			if output == "" {
				cmd.OutOrStdout().Write([]byte(rendered))
				return nil
			}
			return writeBriefing(output, rendered, force)
		},
	}

	resumeCmd.Flags().StringVar(&format, "format", string(resume.FormatTerminal),
		"output format: terminal, markdown or json")
	resumeCmd.Flags().StringVar(&output, "output", "", "write the briefing to a file instead of stdout")
	resumeCmd.Flags().BoolVar(&force, "force", false, "overwrite an existing --output file")
	return resumeCmd
}

// ErrOutputExists reports a refusal to clobber an existing artifact.
var ErrOutputExists = fmt.Errorf("output file already exists")

// writeBriefing writes the artifact atomically, refusing to destroy anything
// the operator did not ask to lose.
func writeBriefing(path, content string, force bool) error {
	info, err := os.Stat(path)
	switch {
	case err == nil && info.IsDir():
		return fmt.Errorf("%s is a directory", path)
	case err == nil && !force:
		return fmt.Errorf("%w: %s (use --force to replace it)", ErrOutputExists, filepath.Clean(path))
	}
	return storage.WriteText(path, content)
}
