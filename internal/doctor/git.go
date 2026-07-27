package doctor

import "github.com/mnafies/foundry/internal/exec"

// NewGitChecker detects Git, the substrate every Foundry workspace is built on.
func NewGitChecker(e exec.Executor) Checker {
	return binaryChecker{
		name:        "Git",
		category:    CategoryEnvironment,
		requirement: Required,
		candidates:  []string{"git"},
		versionArgs: []string{"--version"},
		exec:        e,
	}
}
