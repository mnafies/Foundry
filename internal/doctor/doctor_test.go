package doctor

import (
	"context"
	"testing"

	"github.com/mnafies/foundry/internal/runtime"
)

// fakeExecutor is a host with a fixed set of installed tools. It exists to
// prove the Executor seam: no test here touches the real machine.
type fakeExecutor struct {
	installed map[string]string // binary name -> version banner
}

func (f fakeExecutor) LookPath(name string) (string, error) {
	if _, ok := f.installed[name]; ok {
		return "/usr/bin/" + name, nil
	}
	return "", runtime.ErrNotFound
}

func (f fakeExecutor) Output(_ context.Context, name string, _ ...string) (string, error) {
	return f.installed[name], nil
}

func TestRunnerReportsVersionsAndGaps(t *testing.T) {
	host := fakeExecutor{installed: map[string]string{
		"git":    "git version 2.47.1",
		"go":     "go version go1.26.5 darwin/arm64",
		"claude": "2.0.14 (Claude Code)",
	}}

	report := New(host).Run(context.Background())

	if got, want := report.Passed(), 3; got != want {
		t.Errorf("Passed() = %d, want %d", got, want)
	}
	if got, want := report.Missing(), 4; got != want {
		t.Errorf("Missing() = %d, want %d", got, want)
	}
	if !report.Ready() {
		t.Errorf("Ready() = false, blockers: %v", report.Blockers)
	}

	git := report.Sections[0].Results[0]
	if git.Name != "Git" || git.Version != "2.47.1" || !git.Found {
		t.Errorf("git result = %+v", git)
	}

	docker := report.Sections[0].Results[2]
	if docker.Found || docker.Error == nil {
		t.Errorf("docker result = %+v, want missing with error", docker)
	}
}

func TestRunnerBlocksOnMissingRequirements(t *testing.T) {
	report := New(fakeExecutor{}).Run(context.Background())

	if report.Ready() {
		t.Fatal("Ready() = true on an empty host")
	}
	// Git and Go are required; no provider at all is a third blocker.
	if got, want := len(report.Blockers), 3; got != want {
		t.Errorf("blockers = %v, want %d entries", report.Blockers, want)
	}
}

func TestRunnerSurvivesPanickingChecker(t *testing.T) {
	var runner Runner
	runner.Register("Environment", panicChecker{})

	report := runner.Run(context.Background())

	result := report.Sections[0].Results[0]
	if result.Found || result.Error == nil {
		t.Fatalf("result = %+v, want a recorded failure", result)
	}
}

type panicChecker struct{}

func (panicChecker) Name() string   { return "Boom" }
func (panicChecker) Required() bool { return false }
func (panicChecker) Check(context.Context) Result {
	panic("checker exploded")
}
