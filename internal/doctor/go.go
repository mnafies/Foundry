package doctor

import "github.com/mnafies/foundry/internal/runtime"

// NewGoChecker detects the Go toolchain.
func NewGoChecker(e runtime.Executor) Checker {
	return binaryChecker{
		name:        "Go",
		candidates:  []string{"go"},
		versionArgs: []string{"version"},
		required:    true,
		exec:        e,
	}
}
