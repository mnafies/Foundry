package doctor

import (
	"context"

	"github.com/mnafies/foundry/internal/runtime"
)

// Category groups related checks in the report.
type Category string

const (
	// CategoryEnvironment covers the base toolchain Foundry runs on.
	CategoryEnvironment Category = "Environment"

	// CategoryProviders covers the AI engineers Foundry can put to work.
	CategoryProviders Category = "AI Providers"
)

// Categories lists every category in display order.
func Categories() []Category {
	return []Category{CategoryEnvironment, CategoryProviders}
}

// Requirement states how much Foundry depends on a tool. It is the single
// source of the readiness policy: only Required tools can block the host.
type Requirement int

const (
	// Required tools must be present for Foundry to operate.
	Required Requirement = iota

	// Recommended tools unlock capabilities but never block readiness.
	Recommended

	// Optional tools are nice to have; absence is unremarkable.
	Optional
)

// Result is the verdict of a single check. A missing tool is an ordinary
// Result with Found false, never an application error.
type Result struct {
	Name    string
	Version string
	Found   bool
	Err     error
}

// Checker inspects one aspect of the host environment.
//
// Implementations must never panic and never return an error to the caller:
// a failed check is data, reported through Result.
type Checker interface {
	// Name is the label shown to the operator.
	Name() string

	// Category places the check in the report.
	Category() Category

	// Requirement states whether Foundry can operate without this tool.
	Requirement() Requirement

	// Check runs the inspection. It must honour ctx cancellation.
	Check(ctx context.Context) Result
}

// binaryChecker is the reusable implementation behind every checker in this
// package: resolve a binary, ask it for a version, report what happened.
// Concrete checkers (git, go, docker, orch, providers) are thin constructors
// over it, so there is exactly one detection code path.
type binaryChecker struct {
	name        string
	category    Category
	requirement Requirement
	candidates  []string
	versionArgs []string
	exec        runtime.Executor
}

func (b binaryChecker) Name() string             { return b.name }
func (b binaryChecker) Category() Category       { return b.category }
func (b binaryChecker) Requirement() Requirement { return b.requirement }
func (b binaryChecker) Check(ctx context.Context) Result {
	return fromDetection(b.name, runtime.Detect(ctx, b.exec, b.candidates, b.versionArgs))
}

// fromDetection adapts the runtime's host-level detection into a doctor
// Result. It is the only place the two vocabularies meet.
func fromDetection(name string, d runtime.Detection) Result {
	return Result{
		Name:    name,
		Version: d.Version,
		Found:   d.Found,
		Err:     d.Err,
	}
}
