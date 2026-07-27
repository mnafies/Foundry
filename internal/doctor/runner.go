package doctor

import (
	"context"
	"fmt"
	"sync"
)

// Section groups related checks under one heading in the report.
type Section struct {
	Title   string
	Results []Result
}

// Report is the full outcome of a doctor run.
type Report struct {
	Sections []Section

	// Blockers explain why the environment is not ready. Empty means ready.
	Blockers []string
}

// Ready reports whether the host can run Foundry.
func (r Report) Ready() bool { return len(r.Blockers) == 0 }

// Passed counts checks that found their tool.
func (r Report) Passed() int { return r.count(true) }

// Missing counts checks that did not find their tool.
func (r Report) Missing() int { return r.count(false) }

func (r Report) count(found bool) int {
	var n int
	for _, section := range r.Sections {
		for _, result := range section.Results {
			if result.Found == found {
				n++
			}
		}
	}
	return n
}

// Runner holds the registered checkers and executes them.
// The zero value is ready to use; use New for the standard registry.
type Runner struct {
	sections []*sectionSpec
}

type sectionSpec struct {
	title    string
	anyOf    bool
	checkers []Checker
}

// Register adds checkers to a section, creating it on first use.
// Sections and checkers are reported in registration order.
func (r *Runner) Register(title string, checkers ...Checker) {
	r.section(title).checkers = append(r.section(title).checkers, checkers...)
}

// RegisterAny behaves like Register but marks the section as satisfied by a
// single hit: the environment is only blocked when none of its checks pass.
func (r *Runner) RegisterAny(title string, checkers ...Checker) {
	spec := r.section(title)
	spec.anyOf = true
	spec.checkers = append(spec.checkers, checkers...)
}

func (r *Runner) section(title string) *sectionSpec {
	for _, spec := range r.sections {
		if spec.title == title {
			return spec
		}
	}
	spec := &sectionSpec{title: title}
	r.sections = append(r.sections, spec)
	return spec
}

// Run executes every registered checker concurrently and assembles the report.
// Checks are independent probes of the host, so there is nothing to serialize;
// ordering of the output is preserved regardless of completion order.
func (r *Runner) Run(ctx context.Context) Report {
	report := Report{Sections: make([]Section, len(r.sections))}

	var wg sync.WaitGroup
	for i, spec := range r.sections {
		report.Sections[i] = Section{Title: spec.title, Results: make([]Result, len(spec.checkers))}
		for j, checker := range spec.checkers {
			wg.Add(1)
			go func(section *Section, index int, checker Checker) {
				defer wg.Done()
				section.Results[index] = safeCheck(ctx, checker)
			}(&report.Sections[i], j, checker)
		}
	}
	wg.Wait()

	report.Blockers = r.blockers(report)
	return report
}

func (r *Runner) blockers(report Report) []string {
	var blockers []string
	for i, spec := range r.sections {
		results := report.Sections[i].Results

		if spec.anyOf {
			if !anyFound(results) && len(results) > 0 {
				blockers = append(blockers, fmt.Sprintf("%s: at least one is required", spec.title))
			}
			continue
		}

		for j, checker := range spec.checkers {
			if checker.Required() && !results[j].Found {
				blockers = append(blockers, fmt.Sprintf("%s is required but was not found", checker.Name()))
			}
		}
	}
	return blockers
}

func anyFound(results []Result) bool {
	for _, result := range results {
		if result.Found {
			return true
		}
	}
	return false
}

// safeCheck guarantees the engine's "never panic" contract even if a future
// checker misbehaves: a panic becomes an ordinary failed Result.
func safeCheck(ctx context.Context, checker Checker) (result Result) {
	defer func() {
		if r := recover(); r != nil {
			result = Result{Name: checker.Name(), Error: fmt.Errorf("check panicked: %v", r)}
		}
	}()
	return checker.Check(ctx)
}
