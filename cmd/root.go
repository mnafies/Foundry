// Package cmd wires the Foundry CLI. Commands parse input, delegate to
// internal packages and render results — they hold no business logic.
package cmd

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/spf13/cobra"

	"github.com/mnafies/foundry/internal/version"
)

// ErrReported marks a failure a command has already explained to the user.
// Execute exits non-zero without printing anything further.
var ErrReported = errors.New("reported")

var rootCmd = &cobra.Command{
	Use:     "foundry",
	Short:   version.Tagline,
	Version: version.Version,
	Long: version.Name + " is the " + version.Tagline + `.

Foundry manages AI engineers — Claude Code, Codex, Gemini and ORCH — and puts
them to work building software autonomously: it provisions the environment,
assigns the work, and keeps the org running.`,
	SilenceUsage:  true,
	SilenceErrors: true,
}

// Execute runs the CLI under a signal-aware context. It is called by main.
func Execute() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	err := rootCmd.ExecuteContext(ctx)
	switch {
	case err == nil:
		return
	case errors.Is(err, ErrReported):
		os.Exit(1)
	default:
		fmt.Fprintln(os.Stderr, "foundry:", err)
		os.Exit(1)
	}
}
