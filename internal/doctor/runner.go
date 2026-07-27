package doctor

import (
	"context"
	"fmt"
	"sync"
)

// Section groups the results of one category for display.
type Section struct {
	Category Category
	Results  []Result
}

// Report is the full outcome of a doctor run.
type Report struct {
	Sections []Section

	// Blockers explain why the environment is not ready: one entry per
	// missing Required tool. Empty means ready.
	Blockers []string
}

// Ready reports whether the host can run Foundry. Only Required tools count,
// so a missing AI provider never makes an environment unready.
func (r Report) Ready() bool { return len(r.Blockers) == 0 }

// Passed counts checks, across every category, that found their tool.
func (r Report) Passed() int { return r.count(true) }

// Missing counts checks, across every category, that did not.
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

// Runner executes an injected set of checkers. It knows nothing about any
// individual tool: grouping comes from Category and readiness from
// Requirement, so adding a checker never means touching this file.
type Runner struct {
	checkers []Checker
}

// NewRunner builds a Runner over the given checkers.
func NewRunner(checkers []Checker) *Runner {
	return &Runner{checkers: checkers}
}

// Run executes every checker and assembles the report.
//
// Checks are independent host probes with nothing to serialize, so they run
// concurrently; output order follows Categories() and registration order,
// never completion order.
func (r *Runner) Run(ctx context.Context) Report {
	results := make([]Result, len(r.checkers))

	var wg sync.WaitGroup
	for i, checker := range r.checkers {
		wg.Add(1)
		go func(i int, checker Checker) {
			defer wg.Done()
			results[i] = safeCheck(ctx, checker)
		}(i, checker)
	}
	wg.Wait()

	return Report{
		Sections: r.sections(results),
		Blockers: r.blockers(results),
	}
}

// sections groups results by category, dropping categories nobody registered.
func (r *Runner) sections(results []Result) []Section {
	var sections []Section
	for _, category := range r.categories() {
		section := Section{Category: category}
		for i, checker := range r.checkers {
			if checker.Category() == category {
				section.Results = append(section.Results, results[i])
			}
		}
		sections = append(sections, section)
	}
	return sections
}

// categories returns the known categories that have checkers, followed by any
// category a caller invented that Categories() does not list.
func (r *Runner) categories() []Category {
	seen := make(map[Category]bool, len(r.checkers))
	for _, checker := range r.checkers {
		seen[checker.Category()] = true
	}

	var ordered []Category
	for _, category := range Categories() {
		if seen[category] {
			ordered = append(ordered, category)
			delete(seen, category)
		}
	}
	for _, checker := range r.checkers {
		if category := checker.Category(); seen[category] {
			ordered = append(ordered, category)
			delete(seen, category)
		}
	}
	return ordered
}

func (r *Runner) blockers(results []Result) []string {
	var blockers []string
	for i, checker := range r.checkers {
		if checker.Requirement() == Required && !results[i].Found {
			blockers = append(blockers, fmt.Sprintf("%s is required but was not found", checker.Name()))
		}
	}
	return blockers
}

// safeCheck upholds the engine's "never panic" contract even if a future
// checker misbehaves: a panic becomes an ordinary failed Result.
func safeCheck(ctx context.Context, checker Checker) (result Result) {
	defer func() {
		if r := recover(); r != nil {
			result = Result{Name: checker.Name(), Err: fmt.Errorf("check panicked: %v", r)}
		}
	}()
	return checker.Check(ctx)
}
