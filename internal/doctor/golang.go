package doctor

import "github.com/mnafies/foundry/internal/exec"

// NewGoChecker detects the Go toolchain.
//
// Note the version argument: the Go CLI reports itself with "go version",
// not the "--version" flag every other tool uses.
func NewGoChecker(e exec.Executor) Checker {
	return binaryChecker{
		name:        "Go",
		category:    CategoryEnvironment,
		requirement: Required,
		candidates:  []string{"go"},
		versionArgs: []string{"version"},
		exec:        e,
	}
}
