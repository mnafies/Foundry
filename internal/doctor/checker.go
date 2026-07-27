package doctor

import (
	"context"

	"github.com/mnafies/foundry/internal/runtime"
)

// Result is the verdict of a single check.
type Result struct {
	Name    string
	Version string
	Found   bool
	Error   error
}

// Checker inspects one aspect of the host environment.
//
// Implementations must never panic and must never return an error to the
// caller: a failed check is data, reported through Result.
type Checker interface {
	// Name is the label shown to the operator.
	Name() string

	// Check runs the inspection. It must honour ctx cancellation.
	Check(ctx context.Context) Result

	// Required reports whether Foundry can operate without this tool.
	Required() bool
}

// binaryChecker is the reusable implementation behind every checker in this
// package: resolve a binary, ask it for a version, report what happened.
// Concrete checkers (git, go, docker, orch) are thin constructors over it.
type binaryChecker struct {
	name        string
	candidates  []string
	versionArgs []string
	required    bool
	exec        runtime.Executor
}

func (b binaryChecker) Name() string   { return b.name }
func (b binaryChecker) Required() bool { return b.required }

func (b binaryChecker) Check(ctx context.Context) Result {
	return fromDetection(b.name, runtime.Detect(ctx, b.exec, b.candidates, b.versionArgs))
}

// fromDetection adapts the runtime's host-level detection into a doctor Result.
// It is the only place the two vocabularies meet.
func fromDetection(name string, d runtime.Detection) Result {
	return Result{
		Name:    name,
		Version: d.Version,
		Found:   d.Found,
		Error:   d.Err,
	}
}
