// Package cmd wires the Foundry CLI. Commands define metadata, bind flags,
// invoke an internal service and return errors — they hold no business logic.
package cmd

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/spf13/cobra"

	"github.com/mnafies/foundry/internal/version"
)

// NewRootCommand builds the Foundry command tree. Commands are constructed
// rather than declared as package variables, so nothing here is global mutable
// state and tests can build an isolated CLI per case.
func NewRootCommand() *cobra.Command {
	root := &cobra.Command{
		Use:     "foundry",
		Short:   version.Tagline,
		Version: version.Version,
		Long: version.Name + " is the " + version.Tagline + `.

Foundry manages AI engineers — Claude Code, Codex, Gemini and ORCH — and puts
them to work building software autonomously.`,
		SilenceUsage:  true,
		SilenceErrors: true,
	}

	root.SetVersionTemplate(version.Name + " {{.Version}}\n")
	root.AddCommand(newDoctorCommand(), newVersionCommand())
	return root
}

// Execute runs the CLI under a signal-aware context. It is called by main.
func Execute() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := NewRootCommand().ExecuteContext(ctx); err != nil {
		fmt.Fprintln(os.Stderr, "foundry:", err)
		os.Exit(1)
	}
}
