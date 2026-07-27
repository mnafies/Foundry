package doctor

import "github.com/mnafies/foundry/internal/runtime"

// NewGitChecker detects Git, the substrate every Foundry workspace is built on.
func NewGitChecker(e runtime.Executor) Checker {
	return binaryChecker{
		name:        "Git",
		candidates:  []string{"git"},
		versionArgs: []string{"--version"},
		required:    true,
		exec:        e,
	}
}
