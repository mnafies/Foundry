package work

import "errors"

// Errors reported by the work management infrastructure. Goal, task and plan
// packages define their own domain errors; these are the ones shared across
// all of them.
var (
	// ErrNotInitialized reports a project with no .foundry/work yet.
	ErrNotInitialized = errors.New("work management is not initialized")

	// ErrUnsafePath reports a record ID that would produce an unsafe file
	// name.
	ErrUnsafePath = errors.New("unsafe work management path")
)
