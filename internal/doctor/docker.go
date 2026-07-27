package doctor

import "github.com/mnafies/foundry/internal/runtime"

// NewDockerChecker detects Docker, used to sandbox agent workloads.
// Optional: Foundry runs without it, with sandboxing unavailable.
func NewDockerChecker(e runtime.Executor) Checker {
	return binaryChecker{
		name:        "Docker",
		candidates:  []string{"docker"},
		versionArgs: []string{"--version"},
		exec:        e,
	}
}
