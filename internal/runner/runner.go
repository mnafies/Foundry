// Package runner drives an AI provider's CLI as a controlled subprocess.
//
// internal/provider describes and detects providers; this package executes
// them. The separation matters: detection is read-only and safe to run
// anywhere (doctor, status), while a Runner actually starts a process that
// can write to a worktree. Nothing here invokes a shell, concatenates
// untrusted strings into a command line, or stores a credential — a prompt
// is always passed as a single argument or over stdin, never interpolated.
package runner

import (
	"context"
	"errors"
	"io"
	"time"
)

// Errors reported by this package.
var (
	// ErrUnavailable reports that a provider's CLI could not be found.
	ErrUnavailable = errors.New("provider unavailable")

	// ErrNonInteractiveUnsupported reports a provider whose installed
	// version has no known non-interactive execution mode. Foundry never
	// drives a provider through its interactive UI.
	ErrNonInteractiveUnsupported = errors.New("provider non-interactive mode unsupported")

	// ErrShellDisabled reports an attempt to use the shell adapter without
	// it being explicitly enabled — it is disabled by default because it
	// runs an arbitrary local command rather than a specific, inspectable
	// AI provider CLI.
	ErrShellDisabled = errors.New("shell provider is disabled")
)

// Capabilities is what a Runner discovered about the provider CLI actually
// installed on this host.
type Capabilities struct {
	Available              bool   `json:"available"`
	Version                string `json:"version,omitempty"`
	SupportsNonInteractive bool   `json:"supports_non_interactive"`

	// SupportsScopedPermissions reports whether this adapter can run the
	// provider non-interactively without either (a) prompting for tool
	// approval — which would hang forever with no terminal attached — or
	// (b) having to disable permission checking entirely to avoid that
	// prompt. A Runner reporting false here should not be started: Foundry
	// would rather fail preflight than either hang or grant a provider
	// unrestricted, unreviewed tool access "for convenience".
	SupportsScopedPermissions bool `json:"supports_scoped_permissions"`

	Detail string `json:"detail,omitempty"`
}

// ExecutionSpec is everything a Runner needs to build and start one
// invocation. It carries no credentials: authentication is the provider
// CLI's own concern, resolved from whatever the operator already configured
// outside Foundry.
type ExecutionSpec struct {
	// Prompt is the full instruction text — the contents of prompt.md,
	// assembled by internal/run. It is passed as a single argument or over
	// stdin by each adapter, never split, quoted, or interpreted.
	Prompt string

	// WorkDir is the absolute path of the run's isolated worktree. Every
	// adapter sets this as the subprocess's explicit working directory.
	WorkDir string

	// Timeout bounds the whole invocation.
	Timeout time.Duration

	// Env is the fully-resolved, already-allowlisted set of environment
	// variables ("KEY=VALUE") the subprocess may see. A Runner never adds to
	// this list itself and never passes the caller's entire environment.
	Env []string
}

// Command is the concrete argument-array invocation an adapter would run,
// exposed so it can be inspected, logged, and unit-tested without actually
// starting a process.
type Command struct {
	Path string   `json:"path"`
	Args []string `json:"args"`
}

// ExecutionIO carries the two independent output streams a started process
// writes to. They are never combined: internal/run persists each to its own
// log file.
type ExecutionIO struct {
	Stdout io.Writer
	Stderr io.Writer
}

// ExitResult is how a started process ended.
type ExitResult struct {
	ExitCode int  `json:"exit_code"`
	TimedOut bool `json:"timed_out"`
}

// Process is a running (or just-finished) provider subprocess.
type Process interface {
	// PID is the operating-system process ID, captured the moment the
	// process actually started — never inferred or guessed.
	PID() int

	// Wait blocks until the process exits (or its context's timeout fires)
	// and returns how it ended. It is safe to call exactly once.
	Wait(ctx context.Context) (ExitResult, error)

	// Signal delivers a termination request. On platforms with POSIX
	// signals this is SIGTERM; see process_windows.go for the documented
	// Windows fallback.
	Signal() error

	// Kill forcibly terminates the process and, where the platform
	// supports it, its process group — used after a stop's grace period
	// expires or when --force is given.
	Kill() error
}

// Runner drives one provider's CLI.
type Runner interface {
	// ID is the stable machine-readable provider key (e.g. "codex").
	ID() string

	// Inspect discovers what this host's installed CLI can actually do,
	// without starting an execution.
	Inspect(ctx context.Context) (Capabilities, error)

	// BuildCommand renders the concrete invocation for spec, without
	// starting it — used to show an operator exactly what will run, and to
	// unit-test argument construction without a real subprocess.
	BuildCommand(spec ExecutionSpec) (Command, error)

	// Start runs the command and returns immediately once the process has
	// actually started (its PID is known); it does not wait for exit.
	Start(ctx context.Context, spec ExecutionSpec, io ExecutionIO) (Process, error)
}

// Registry resolves a provider ID to its Runner.
type Registry struct {
	runners map[string]Runner
}

// NewRegistry returns a Registry over the given runners, keyed by their own
// ID() — the real providers by default (see Default), or fakes in tests.
func NewRegistry(runners ...Runner) *Registry {
	r := &Registry{runners: make(map[string]Runner, len(runners))}
	for _, one := range runners {
		r.runners[one.ID()] = one
	}
	return r
}

// Find resolves a provider ID to its Runner.
func (r *Registry) Find(id string) (Runner, bool) {
	one, ok := r.runners[id]
	return one, ok
}
