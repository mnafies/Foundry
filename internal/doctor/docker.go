package doctor

import "github.com/mnafies/foundry/internal/runtime"

// NewDockerChecker detects the Docker CLI, used to sandbox agent workloads.
//
// This release deliberately checks for the CLI only: "docker --version" answers
// from the client alone, so a stopped daemon does not report Docker as missing.
// Daemon reachability is a separate concern for a later release.
func NewDockerChecker(e runtime.Executor) Checker {
	return binaryChecker{
		name:        "Docker",
		category:    CategoryEnvironment,
		requirement: Recommended,
		candidates:  []string{"docker"},
		versionArgs: []string{"--version"},
		exec:        e,
	}
}
