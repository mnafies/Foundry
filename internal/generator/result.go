package generator

// ResultVersion is the schema version of the generator's structured output.
const ResultVersion = 1

// Statuses reported by a generator run.
const (
	StatusSuccess = "success"
	StatusPlanned = "planned"
)

// Result is the structured outcome of a generation or a dry run. It is the
// schema of "foundry init --json" and is versioned independently of the
// application.
type Result struct {
	Version int    `json:"version"`
	Status  string `json:"status"`
	DryRun  bool   `json:"dry_run"`

	Project ResultProject `json:"project"`

	Stack        string `json:"stack"`
	Deployment   string `json:"deployment"`
	Provider     string `json:"provider"`
	Orchestrator string `json:"orchestrator"`

	RuntimeInitialized   bool `json:"runtime_initialized"`
	GitInitialized       bool `json:"git_initialized"`
	InitialCommitCreated bool `json:"initial_commit_created"`

	FilesCreated int      `json:"files_created"`
	Files        []string `json:"files,omitempty"`

	Checks   []Check  `json:"checks,omitempty"`
	Warnings []string `json:"warnings"`
}

// ResultProject identifies the generated project.
type ResultProject struct {
	Name        string `json:"name"`
	Slug        string `json:"slug"`
	Module      string `json:"module,omitempty"`
	Description string `json:"description"`
	Directory   string `json:"directory"`
	Branch      string `json:"branch,omitempty"`
}

// Check is one validation performed during planning or generation.
type Check struct {
	Name    string `json:"name"`
	OK      bool   `json:"ok"`
	Skipped bool   `json:"skipped,omitempty"`
	Detail  string `json:"detail,omitempty"`
}

// Failed reports whether any check did not pass.
func (r Result) Failed() bool {
	for _, check := range r.Checks {
		if !check.OK && !check.Skipped {
			return true
		}
	}
	return false
}

// Error is the machine-readable failure shape for JSON mode.
type Error struct {
	Version int    `json:"version"`
	Status  string `json:"status"`
	Code    string `json:"code"`
	Message string `json:"message"`
}

// NewError builds the structured error for an failed run.
func NewError(err error) Error {
	return Error{
		Version: ResultVersion,
		Status:  "error",
		Code:    Code(err),
		Message: err.Error(),
	}
}

// newResult seeds a Result from a specification.
func newResult(spec Specification, dryRun bool) Result {
	status := StatusSuccess
	if dryRun {
		status = StatusPlanned
	}
	return Result{
		Version: ResultVersion,
		Status:  status,
		DryRun:  dryRun,
		Project: ResultProject{
			Name:        spec.Project.Name,
			Slug:        spec.Project.Slug,
			Module:      spec.Project.Module,
			Description: spec.Project.Description,
			Directory:   spec.Project.Directory,
		},
		Stack:        string(spec.Stack.Type),
		Deployment:   string(spec.Deployment.Type),
		Provider:     string(spec.Runtime.Provider),
		Orchestrator: string(spec.Runtime.Orchestrator),
		Warnings:     []string{},
	}
}

func (r *Result) pass(name, detail string) {
	r.Checks = append(r.Checks, Check{Name: name, OK: true, Detail: detail})
}

func (r *Result) skip(name, detail string) {
	r.Checks = append(r.Checks, Check{Name: name, OK: true, Skipped: true, Detail: detail})
	r.Warnings = append(r.Warnings, name+" skipped: "+detail)
}

func (r *Result) fail(name, detail string) {
	r.Checks = append(r.Checks, Check{Name: name, OK: false, Detail: detail})
}

func (r *Result) warn(message string) {
	r.Warnings = append(r.Warnings, message)
}
