package runner

import (
	"context"
)

// shellRunner runs an arbitrary local command rather than a specific AI
// provider CLI. It exists for local testing and for a project that wants to
// wire in a scripted or human-operated "provider" instead of a real one, and
// is disabled by default (internal/run's config carries
// execution.allow_shell_provider, defaulting to false) precisely because it
// has no fixed, inspectable command surface the way claude/codex/gemini do.
type shellRunner struct {
	command []string
	enabled bool
}

// NewShellRunner returns a Runner that executes command (an argument array,
// never a shell string) when enabled is true. When disabled, every method
// reports ErrShellDisabled rather than silently doing nothing.
func NewShellRunner(command []string, enabled bool) Runner {
	return &shellRunner{command: command, enabled: enabled}
}

func (r *shellRunner) ID() string { return "shell" }

func (r *shellRunner) Inspect(ctx context.Context) (Capabilities, error) {
	if !r.enabled {
		return Capabilities{}, ErrShellDisabled
	}
	if len(r.command) == 0 {
		return Capabilities{}, ErrUnavailable
	}
	return Capabilities{Available: true, SupportsNonInteractive: true, Detail: "shell provider (local command)"}, nil
}

func (r *shellRunner) BuildCommand(spec ExecutionSpec) (Command, error) {
	if !r.enabled {
		return Command{}, ErrShellDisabled
	}
	if err := validateSpec(spec); err != nil {
		return Command{}, err
	}
	if len(r.command) == 0 {
		return Command{}, ErrUnavailable
	}
	return Command{Path: r.command[0], Args: append(append([]string(nil), r.command[1:]...), spec.Prompt)}, nil
}

func (r *shellRunner) Start(ctx context.Context, spec ExecutionSpec, io ExecutionIO) (Process, error) {
	if !r.enabled {
		return nil, ErrShellDisabled
	}
	cmd, err := r.BuildCommand(spec)
	if err != nil {
		return nil, err
	}
	return startProcess(ctx, cmd.Path, cmd.Args, spec.WorkDir, spec.Env, io, timeoutOrDefault(spec.Timeout))
}
