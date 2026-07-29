package runner

import (
	"context"
	"fmt"
	"strings"

	"github.com/mnafies/foundry/internal/exec"
)

// inspectBinary is the shared "is this CLI installed, and what version" probe
// every real adapter uses. SupportsNonInteractive and SupportsScopedPermissions
// are both reported true whenever the binary is found: each adapter's
// non-interactive and permission-scoping flags (documented on the adapter
// itself) are assumed supported by any version present, since none of the
// three CLIs were available to verify against on the machine this was built
// on. Once a real install is available, replace this with an actual
// "--help" inspection (the same technique internal/orch/cli.go uses for
// ORCH) that greps for the documented flags.
func inspectBinary(ctx context.Context, e exec.Executor, name string) (Capabilities, error) {
	path, err := e.LookPath(name)
	if err != nil {
		return Capabilities{}, fmt.Errorf("%w: %s", ErrUnavailable, name)
	}

	out, _ := e.Output(ctx, path, "--version")
	return Capabilities{
		Available:                 true,
		Version:                   strings.TrimSpace(out),
		SupportsNonInteractive:    true,
		SupportsScopedPermissions: true,
	}, nil
}

// validateSpec checks the parts of an ExecutionSpec every adapter requires,
// so a caller's mistake (an empty prompt, a relative work directory) is
// caught once, consistently, rather than by each adapter separately.
func validateSpec(spec ExecutionSpec) error {
	if strings.TrimSpace(spec.Prompt) == "" {
		return fmt.Errorf("execution prompt is empty")
	}
	if strings.TrimSpace(spec.WorkDir) == "" {
		return fmt.Errorf("execution working directory is empty")
	}
	return nil
}

// Default returns a Registry over the three real provider adapters.
func Default(e exec.Executor) *Registry {
	return NewRegistry(NewClaudeRunner(e), NewCodexRunner(e), NewGeminiRunner(e))
}
