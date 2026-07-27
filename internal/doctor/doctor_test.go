package doctor

import (
	"context"
	"strings"
	"testing"

	"github.com/mnafies/foundry/internal/runtime"
)

// fakeExecutor is a host with a fixed set of installed tools. It exists to
// prove the Executor seam: no test in this package touches the real machine,
// so results never depend on what the developer happens to have installed.
type fakeExecutor struct {
	installed map[string]string // binary name -> version banner ("" = silent)
}

func newFakeHost(tools map[string]string) fakeExecutor {
	return fakeExecutor{installed: tools}
}

func (f fakeExecutor) LookPath(name string) (string, error) {
	if _, ok := f.installed[name]; ok {
		return "/fake/bin/" + name, nil
	}
	return "", runtime.ErrNotFound
}

func (f fakeExecutor) Output(_ context.Context, name string, _ ...string) (string, error) {
	return f.installed[name], nil
}

// runOn inspects a fake host with the standard registry.
func runOn(t *testing.T, tools map[string]string) Report {
	t.Helper()
	return NewRunner(DefaultCheckers(newFakeHost(tools))).Run(context.Background())
}

// resultFor finds a check by name anywhere in the report.
func resultFor(t *testing.T, report Report, name string) Result {
	t.Helper()
	for _, section := range report.Sections {
		for _, result := range section.Results {
			if result.Name == name {
				return result
			}
		}
	}
	t.Fatalf("no result named %q in report", name)
	return Result{}
}

func TestInstalledToolIsDetectedWithVersion(t *testing.T) {
	report := runOn(t, map[string]string{"git": "git version 2.47.1"})

	git := resultFor(t, report, "Git")
	if !git.Found {
		t.Fatalf("Git result = %+v, want found", git)
	}
	if git.Version != "git version 2.47.1" {
		t.Errorf("Version = %q, want the full banner", git.Version)
	}
	if git.Err != nil {
		t.Errorf("Err = %v, want nil", git.Err)
	}
}

func TestMissingToolIsANormalResult(t *testing.T) {
	report := runOn(t, nil)

	docker := resultFor(t, report, "Docker")
	if docker.Found {
		t.Errorf("Docker found on an empty host")
	}
	if docker.Err == nil {
		t.Errorf("Err = nil, want ErrNotFound recorded on the result")
	}
	if docker.Version != "" {
		t.Errorf("Version = %q, want empty", docker.Version)
	}
}

func TestInstalledToolWithoutVersionStaysFound(t *testing.T) {
	report := runOn(t, map[string]string{"orch": ""})

	orch := resultFor(t, report, "ORCH")
	if !orch.Found {
		t.Errorf("ORCH result = %+v, want found despite the empty version", orch)
	}
	if orch.Version != "" {
		t.Errorf("Version = %q, want empty", orch.Version)
	}
}

func TestSummaryCounts(t *testing.T) {
	report := runOn(t, map[string]string{
		"git":    "git version 2.47.1",
		"go":     "go version go1.26.5 darwin/arm64",
		"claude": "2.0.14 (Claude Code)",
	})

	// Seven checkers ship by default: git, go, docker, orch + three providers.
	if got, want := report.Passed(), 3; got != want {
		t.Errorf("Passed() = %d, want %d", got, want)
	}
	if got, want := report.Missing(), 4; got != want {
		t.Errorf("Missing() = %d, want %d", got, want)
	}
	if got, want := report.Passed()+report.Missing(), len(DefaultCheckers(newFakeHost(nil))); got != want {
		t.Errorf("counts cover %d checks, want all %d", got, want)
	}
}

func TestReadyWhenGitAndGoArePresent(t *testing.T) {
	report := runOn(t, map[string]string{
		"git": "git version 2.47.1",
		"go":  "go version go1.26.5 darwin/arm64",
	})

	if !report.Ready() {
		t.Errorf("Ready() = false with git and go present, blockers: %v", report.Blockers)
	}
}

func TestMissingOptionalProvidersDoNotBlockReadiness(t *testing.T) {
	report := runOn(t, map[string]string{
		"git": "git version 2.47.1",
		"go":  "go version go1.26.5 darwin/arm64",
	})

	for _, name := range []string{"Claude Code", "Codex", "Gemini", "Docker", "ORCH"} {
		if resultFor(t, report, name).Found {
			t.Fatalf("%s unexpectedly found on this fake host", name)
		}
	}
	if !report.Ready() {
		t.Errorf("Ready() = false; optional providers and recommended tools must not block")
	}
	if len(report.Blockers) != 0 {
		t.Errorf("Blockers = %v, want none", report.Blockers)
	}
}

func TestNotReadyWhenRequiredToolIsMissing(t *testing.T) {
	tests := map[string]map[string]string{
		"git missing": {"go": "go version go1.26.5"},
		"go missing":  {"git": "git version 2.47.1"},
		"both missing": {
			"docker": "Docker version 27.4.0, build bde2b89",
			"claude": "2.0.14",
		},
	}

	for name, tools := range tests {
		t.Run(name, func(t *testing.T) {
			report := runOn(t, tools)

			if report.Ready() {
				t.Fatal("Ready() = true, want false")
			}
			if len(report.Blockers) == 0 {
				t.Error("Blockers is empty, want an explanation per missing requirement")
			}
			for _, blocker := range report.Blockers {
				if !strings.Contains(blocker, "required") {
					t.Errorf("blocker %q does not explain the requirement", blocker)
				}
			}
		})
	}
}

func TestReportIsGroupedByCategoryInOrder(t *testing.T) {
	report := runOn(t, nil)

	if got, want := len(report.Sections), 2; got != want {
		t.Fatalf("sections = %d, want %d", got, want)
	}
	if report.Sections[0].Category != CategoryEnvironment {
		t.Errorf("first section = %q, want %q", report.Sections[0].Category, CategoryEnvironment)
	}
	if report.Sections[1].Category != CategoryProviders {
		t.Errorf("second section = %q, want %q", report.Sections[1].Category, CategoryProviders)
	}
	for _, section := range report.Sections {
		for _, result := range section.Results {
			if result.Name == "" {
				t.Errorf("result in %q has no name", section.Category)
			}
		}
	}
}

func TestProviderCheckersAreOptional(t *testing.T) {
	for _, checker := range ProviderCheckers(newFakeHost(nil)) {
		if checker.Requirement() != Optional {
			t.Errorf("%s requirement = %v, want Optional", checker.Name(), checker.Requirement())
		}
		if checker.Category() != CategoryProviders {
			t.Errorf("%s category = %q, want %q", checker.Name(), checker.Category(), CategoryProviders)
		}
	}
}

func TestRunnerSurvivesPanickingChecker(t *testing.T) {
	report := NewRunner([]Checker{panicChecker{}}).Run(context.Background())

	result := report.Sections[0].Results[0]
	if result.Found || result.Err == nil {
		t.Fatalf("result = %+v, want a recorded failure instead of a crash", result)
	}
}

type panicChecker struct{}

func (panicChecker) Name() string             { return "Boom" }
func (panicChecker) Category() Category       { return CategoryEnvironment }
func (panicChecker) Requirement() Requirement { return Optional }
func (panicChecker) Check(context.Context) Result {
	panic("checker exploded")
}
