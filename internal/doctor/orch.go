package doctor

import "github.com/mnafies/foundry/internal/runtime"

// NewOrchChecker detects ORCH, Foundry's multi-agent orchestrator.
// Optional: Foundry falls back to single-agent execution without it.
func NewOrchChecker(e runtime.Executor) Checker {
	return binaryChecker{
		name:        "ORCH",
		candidates:  []string{"orch"},
		versionArgs: []string{"--version"},
		exec:        e,
	}
}
