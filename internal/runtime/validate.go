package runtime

import (
	"errors"
	"fmt"

	"github.com/mnafies/foundry/internal/constitution"
	"github.com/mnafies/foundry/internal/memory"
	"github.com/mnafies/foundry/internal/project"
	"github.com/mnafies/foundry/internal/state"
	"github.com/mnafies/foundry/internal/storage"
)

// Check is the verdict on one runtime resource.
type Check struct {
	Name   string `json:"name"`
	OK     bool   `json:"ok"`
	Detail string `json:"detail,omitempty"`
}

// ValidationReport is the outcome of inspecting a whole runtime.
type ValidationReport struct {
	Root   string  `json:"root"`
	Checks []Check `json:"checks"`
}

// Valid reports whether every check passed.
func (r ValidationReport) Valid() bool {
	for _, check := range r.Checks {
		if !check.OK {
			return false
		}
	}
	return len(r.Checks) > 0
}

// Failures returns the checks that did not pass.
func (r ValidationReport) Failures() []Check {
	var failures []Check
	for _, check := range r.Checks {
		if !check.OK {
			failures = append(failures, check)
		}
	}
	return failures
}

// Names of the checks, in report order.
const (
	checkDirectory    = "Runtime directory"
	checkConfig       = "Configuration"
	checkProject      = "Project metadata"
	checkState        = "Project state"
	checkConstitution = "Constitution"
	checkContext      = "Current context"
)

// ValidateRuntime inspects every runtime document and reports per-resource
// results. Unlike Open it never stops at the first problem: an operator fixing
// a broken runtime wants the whole list.
//
// Malformed user files are findings, never panics.
func ValidateRuntime(root string) ValidationReport {
	layout := NewLayout(root)
	report := ValidationReport{Root: root}

	initialized, err := storage.Exists(layout.Dir)
	switch {
	case err != nil:
		report.fail(checkDirectory, err.Error())
		return report
	case !initialized:
		report.fail(checkDirectory, DirName+" not found — run \"foundry runtime init\"")
		return report
	}
	report.pass(checkDirectory, layout.Rel(layout.Dir))

	cfg, ok := validateConfig(&report, layout)
	if !ok {
		// Without a trustworthy config the remaining paths are unknown.
		return report
	}
	resolved, err := layout.Resolve(cfg)
	if err != nil {
		report.fail(checkConfig, err.Error())
		return report
	}

	validateProject(&report, resolved.Project)
	validateState(&report, resolved.State)
	validateConstitution(&report, resolved.Constitution)
	validateContext(&report, resolved.Context)
	validateMemory(&report, resolved.Memory)
	return report
}

func validateConfig(report *ValidationReport, layout Layout) (Config, bool) {
	var cfg Config
	if err := storage.ReadYAML(layout.ConfigPath(), &cfg); err != nil {
		report.fail(checkConfig, describe(err))
		return Config{}, false
	}
	if err := Validate(cfg, layout); err != nil {
		report.fail(checkConfig, describe(err))
		return Config{}, false
	}
	report.pass(checkConfig, fmt.Sprintf("schema v%d", cfg.Version))
	return cfg, true
}

func validateProject(report *ValidationReport, path string) {
	var metadata project.Metadata
	if err := storage.ReadYAML(path, &metadata); err != nil {
		report.fail(checkProject, describe(err))
		return
	}
	if err := project.Validate(metadata); err != nil {
		report.fail(checkProject, describe(err))
		return
	}
	report.pass(checkProject, metadata.ID)
}

func validateState(report *ValidationReport, path string) {
	var current state.State
	if err := storage.ReadYAML(path, &current); err != nil {
		report.fail(checkState, describe(err))
		return
	}
	if err := state.Validate(current); err != nil {
		report.fail(checkState, describe(err))
		return
	}
	report.pass(checkState, fmt.Sprintf("%s / %s", current.Lifecycle, current.Phase))
}

func validateConstitution(report *ValidationReport, path string) {
	text, err := storage.ReadText(path)
	if err != nil {
		report.fail(checkConstitution, describe(err))
		return
	}
	if err := constitution.Validate(text); err != nil {
		report.fail(checkConstitution, describe(err))
		return
	}
	report.pass(checkConstitution, fmt.Sprintf("%d rules", len(constitution.Rules(text, 0))))
}

func validateContext(report *ValidationReport, path string) {
	if _, err := storage.ReadText(path); err != nil {
		report.fail(checkContext, describe(err))
		return
	}
	report.pass(checkContext, "")
}

func validateMemory(report *ValidationReport, paths map[memory.Category]string) {
	for _, category := range memory.Categories() {
		name := memoryCheckName(category)
		path, ok := paths[category]
		if !ok {
			report.fail(name, "no file configured")
			continue
		}

		var file memory.File
		if err := storage.ReadYAML(path, &file); err != nil {
			report.fail(name, describe(err))
			continue
		}
		if err := memory.Validate(category, file); err != nil {
			report.fail(name, describe(err))
			continue
		}
		report.pass(name, fmt.Sprintf("%d entries", len(file.Entries)))
	}
}

func memoryCheckName(category memory.Category) string {
	switch category {
	case memory.Decision:
		return "Decision memory"
	case memory.Fact:
		return "Fact memory"
	case memory.Lesson:
		return "Lesson memory"
	default:
		return string(category) + " memory"
	}
}

func (r *ValidationReport) pass(name, detail string) {
	r.Checks = append(r.Checks, Check{Name: name, OK: true, Detail: detail})
}

func (r *ValidationReport) fail(name, detail string) {
	r.Checks = append(r.Checks, Check{Name: name, OK: false, Detail: detail})
}

// describe turns an internal error into something an operator can act on,
// without leaking a stack of wrapped implementation detail.
func describe(err error) string {
	switch {
	case errors.Is(err, storage.ErrNotFound):
		return "file not found"
	case errors.Is(err, storage.ErrMalformed):
		return "malformed YAML"
	case errors.Is(err, storage.ErrUnsafePath):
		return "configured path escapes " + DirName
	case errors.Is(err, storage.ErrTooLarge):
		return "file exceeds the runtime size limit"
	default:
		return err.Error()
	}
}
