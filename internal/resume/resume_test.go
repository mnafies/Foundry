package resume

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mnafies/foundry/internal/clock"
	"github.com/mnafies/foundry/internal/id"
	"github.com/mnafies/foundry/internal/memory"
	"github.com/mnafies/foundry/internal/runtime"
)

var testTime = time.Date(2026, 7, 1, 10, 0, 0, 0, time.UTC)

// fakeHost is a machine with a scripted set of tools and Git answers, so a
// briefing can be asserted exactly without touching the developer's setup.
type fakeHost struct {
	installed map[string]string
	git       map[string]string
	dirty     bool
	noGit     bool
}

func (f fakeHost) LookPath(name string) (string, error) {
	if name == "git" {
		if f.noGit {
			return "", errors.New("not found")
		}
		return "/fake/bin/git", nil
	}
	if _, ok := f.installed[name]; ok {
		return "/fake/bin/" + name, nil
	}
	return "", errors.New("not found")
}

func (f fakeHost) Output(_ context.Context, name string, args ...string) (string, error) {
	if name != "git" {
		return f.installed[name], nil
	}

	joined := strings.Join(args, " ")
	switch {
	case strings.Contains(joined, "rev-parse --abbrev-ref"):
		return "feature/runtime-foundation", nil
	case strings.Contains(joined, "status --porcelain"):
		if f.dirty {
			return " M internal/resume/resume.go\n?? notes.md", nil
		}
		return "", nil
	case strings.Contains(joined, "log"):
		return "caa8dd4\x1ffix(doctor): replace placeholder\n44758df\x1fmerge: bring doctor engine", nil
	case strings.Contains(joined, "config --get remote.origin.url"):
		return "git@example.invalid:mnafies/foundry.git", nil
	}
	if out, ok := f.git[joined]; ok {
		return out, nil
	}
	return "", errors.New("unsupported command")
}

// briefingFor initializes a project, seeds memory and builds a briefing.
func briefingFor(t *testing.T, host fakeHost) Briefing {
	t.Helper()

	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := runtime.Init(context.Background(), root, runtime.Options{
		Clock: clock.Fixed(testTime),
		IDs:   id.Sequence(),
		Exec:  host,
	}); err != nil {
		t.Fatal(err)
	}

	rt, err := runtime.Open(root, runtime.LoadOptions{Clock: clock.Fixed(testTime), IDs: id.Sequence()})
	if err != nil {
		t.Fatal(err)
	}
	seed(t, rt)

	// Reload so the briefing reads the memory back from disk.
	rt, err = runtime.Open(root, runtime.LoadOptions{Clock: clock.Fixed(testTime), IDs: id.Sequence()})
	if err != nil {
		t.Fatal(err)
	}

	briefing, err := Build(context.Background(), rt, runtime.ValidateRuntime(root), Options{Exec: host})
	if err != nil {
		t.Fatalf("Build() error = %v", err)
	}
	return briefing
}

func seed(t *testing.T, rt *runtime.Runtime) {
	t.Helper()

	entries := []struct {
		category memory.Category
		title    string
	}{
		{memory.Decision, "Use YAML for v0.1 state"},
		{memory.Fact, "Foundry module is github.com/mnafies/foundry"},
		{memory.Lesson, "Placeholder output is not completion"},
	}
	for _, entry := range entries {
		if _, err := rt.Memory.Add(entry.category, memory.Input{
			Title:   entry.title,
			Content: "Content of: " + entry.title,
			Tags:    []string{"architecture"},
		}); err != nil {
			t.Fatal(err)
		}
	}
}

func fullHost() fakeHost {
	return fakeHost{installed: map[string]string{
		"claude": "2.0.14",
		"codex":  "0.45.0",
		"gemini": "1.2.0",
		"orch":   "1.0.31",
	}}
}

func TestTerminalBriefingCarriesStateMemoryAndRuntime(t *testing.T) {
	out, err := Render(briefingFor(t, fullHost()), FormatTerminal)
	if err != nil {
		t.Fatalf("Render() error = %v", err)
	}

	want := []string{
		"Foundry Resume Briefing",
		"Current State",
		"Lifecycle: active",
		"Phase: foundation",
		"Milestone: v0.1",
		"Goal: Build the Foundry project runtime",
		"Branch: feature/runtime-foundation",
		"Working Tree: clean",
		"caa8dd4 fix(doctor): replace placeholder",
		"Important Decisions",
		"Use YAML for v0.1 state",
		"Known Facts",
		"Lessons",
		"Operational Rules",
		"Current Context",
		"Available Runtime",
		"Claude Code: available",
		"ORCH: available",
		"Recommended Next Action",
	}
	for _, fragment := range want {
		if !strings.Contains(out, fragment) {
			t.Errorf("terminal briefing missing %q", fragment)
		}
	}
}

func TestMarkdownBriefingHasRequiredHeadings(t *testing.T) {
	out, err := Render(briefingFor(t, fullHost()), FormatMarkdown)
	if err != nil {
		t.Fatalf("Render() error = %v", err)
	}

	for _, heading := range []string{
		"# Resume Briefing:",
		"## Project",
		"## Current State",
		"## Git",
		"## Important Decisions",
		"## Known Facts",
		"## Lessons",
		"## Operational Rules",
		"## Current Context",
		"## Available Runtime",
		"## Recommended Next Action",
	} {
		if !strings.Contains(out, heading) {
			t.Errorf("markdown briefing missing heading %q", heading)
		}
	}
	if strings.Contains(out, "\033[") {
		t.Error("markdown briefing contains ANSI styling")
	}
}

func TestJSONBriefingIsValidAndTyped(t *testing.T) {
	out, err := Render(briefingFor(t, fullHost()), FormatJSON)
	if err != nil {
		t.Fatalf("Render() error = %v", err)
	}

	var decoded Briefing
	if err := json.Unmarshal([]byte(out), &decoded); err != nil {
		t.Fatalf("briefing is not valid JSON: %v", err)
	}
	if decoded.Version != 1 {
		t.Errorf("version = %d, want 1", decoded.Version)
	}
	if len(decoded.Decisions) != 1 || decoded.Decisions[0].Title != "Use YAML for v0.1 state" {
		t.Errorf("decisions = %+v", decoded.Decisions)
	}
	if decoded.Git.Branch != "feature/runtime-foundation" {
		t.Errorf("branch = %q", decoded.Git.Branch)
	}
	if decoded.NextStep == "" {
		t.Error("recommended next action is empty")
	}
	for _, symbol := range []string{"✓", "✗", "----"} {
		if strings.Contains(out, symbol) {
			t.Errorf("JSON briefing contains decoration %q", symbol)
		}
	}
}

func TestDirtyWorkingTreeIsRepresented(t *testing.T) {
	host := fullHost()
	host.dirty = true

	briefing := briefingFor(t, host)

	if briefing.Git.Clean {
		t.Error("Clean = true for a dirty working tree")
	}
	if briefing.Git.WorkingTree() != "dirty" {
		t.Errorf("WorkingTree() = %q, want dirty", briefing.Git.WorkingTree())
	}

	out, err := Render(briefing, FormatTerminal)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "Working Tree: dirty") {
		t.Error("terminal briefing does not report the dirty tree")
	}
}

// A machine without ORCH still gets a briefing; the gap is stated, not fatal.
func TestMissingOrchestratorIsRepresentedWithoutFailure(t *testing.T) {
	host := fakeHost{installed: map[string]string{"claude": "2.0.14"}}

	briefing := briefingFor(t, host)

	if briefing.Runtime.Orchestrator.Available {
		t.Error("orchestrator reported available on a host without ORCH")
	}
	out, err := Render(briefing, FormatMarkdown)
	if err != nil {
		t.Fatalf("Render() error = %v", err)
	}
	if !strings.Contains(out, "ORCH: not installed") {
		t.Errorf("briefing does not state the missing orchestrator:\n%s", out)
	}
}

func TestBriefingSurvivesAMachineWithoutGit(t *testing.T) {
	host := fullHost()
	host.noGit = true

	briefing := briefingFor(t, host)

	if briefing.Git.Available {
		t.Error("Git reported available on a machine without it")
	}
	out, err := Render(briefing, FormatTerminal)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "Git is not available") {
		t.Error("briefing does not explain the missing Git")
	}
}

func TestParseFormatRejectsUnsupportedFormats(t *testing.T) {
	for _, valid := range []string{"terminal", "markdown", "json"} {
		if _, err := ParseFormat(valid); err != nil {
			t.Errorf("ParseFormat(%q) error = %v", valid, err)
		}
	}
	for _, invalid := range []string{"", "yaml", "html", "TERMINAL"} {
		if _, err := ParseFormat(invalid); !errors.Is(err, ErrUnsupportedFormat) {
			t.Errorf("ParseFormat(%q) error = %v, want ErrUnsupportedFormat", invalid, err)
		}
	}
	if _, err := Render(Briefing{}, Format("xml")); !errors.Is(err, ErrUnsupportedFormat) {
		t.Errorf("Render() error = %v, want ErrUnsupportedFormat", err)
	}
}

func TestBuildRefusesAnUnreadableProject(t *testing.T) {
	_, err := Build(context.Background(), nil, runtime.ValidationReport{}, Options{Exec: fullHost()})

	if err == nil {
		t.Error("Build(nil) = nil error, want a refusal to brief an unreadable project")
	}
}
