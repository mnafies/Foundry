package status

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
	"github.com/mnafies/foundry/internal/doctor"
	"github.com/mnafies/foundry/internal/id"
	"github.com/mnafies/foundry/internal/runtime"
	"github.com/mnafies/foundry/internal/state"
)

var testTime = time.Date(2026, 7, 1, 10, 0, 0, 0, time.UTC)

// fakeHost reports a fixed set of installed tools, so status never depends on
// what the developer has on their machine.
type fakeHost struct {
	installed map[string]string
}

func (f fakeHost) LookPath(name string) (string, error) {
	if _, ok := f.installed[name]; ok {
		return "/fake/bin/" + name, nil
	}
	return "", errors.New("not found")
}

func (f fakeHost) Output(_ context.Context, name string, _ ...string) (string, error) {
	return f.installed[name], nil
}

// initializedRepo returns a repository with a valid runtime.
func initializedRepo(t *testing.T) string {
	t.Helper()

	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	opts := runtime.Options{
		Clock: clock.Fixed(testTime),
		IDs:   id.Sequence(),
		Exec:  fakeHost{},
	}
	if _, err := runtime.Init(context.Background(), root, opts); err != nil {
		t.Fatal(err)
	}
	return root
}

func buildStatus(t *testing.T, root string, host fakeHost) Status {
	t.Helper()

	validation := runtime.ValidateRuntime(root)
	rt, err := runtime.Open(root, runtime.LoadOptions{})
	if err != nil && !errors.Is(err, runtime.ErrNotInitialized) {
		rt = nil
	}
	return Build(context.Background(), rt, validation, Options{Exec: host})
}

func TestStatusLoadsAnInitializedProject(t *testing.T) {
	root := initializedRepo(t)

	got := buildStatus(t, root, fakeHost{installed: map[string]string{"claude": "2.0.0"}})

	if got.Project.ID == "" {
		t.Error("project ID is empty")
	}
	if got.Project.Lifecycle != state.LifecycleActive {
		t.Errorf("lifecycle = %q, want active", got.Project.Lifecycle)
	}
	if got.Project.Phase != state.PhaseFoundation {
		t.Errorf("phase = %q, want foundation", got.Project.Phase)
	}
	if got.Goal == "" {
		t.Error("goal is empty")
	}
	if got.LastRun.Status != state.RunNever {
		t.Errorf("last run = %q, want never", got.LastRun.Status)
	}
	if len(got.Runtime) == 0 {
		t.Error("runtime checks are missing")
	}
}

func TestReadyWithAValidRuntimeAndOneProvider(t *testing.T) {
	root := initializedRepo(t)

	got := buildStatus(t, root, fakeHost{installed: map[string]string{"codex": "0.1.0"}})

	if !got.Ready {
		t.Errorf("Ready = false, issues: %v", got.Issues)
	}
	if len(got.Issues) != 0 {
		t.Errorf("Issues = %v, want none", got.Issues)
	}
}

// ORCH is recommended, never required for basic readiness.
func TestReadyWithoutOrchestrator(t *testing.T) {
	root := initializedRepo(t)

	got := buildStatus(t, root, fakeHost{installed: map[string]string{"gemini": "1.0.0"}})

	if got.Orchestrator.Available {
		t.Fatal("test host unexpectedly reports ORCH")
	}
	if !got.Ready {
		t.Errorf("Ready = false without ORCH, issues: %v", got.Issues)
	}
}

func TestDegradedWhenNoProviderIsInstalled(t *testing.T) {
	root := initializedRepo(t)

	got := buildStatus(t, root, fakeHost{})

	if got.Ready {
		t.Error("Ready = true with no AI provider installed")
	}
	if len(got.Issues) == 0 {
		t.Fatal("no issue explains the degraded status")
	}
	for _, provider := range got.Providers {
		if provider.Available {
			t.Errorf("provider %s reported available on an empty host", provider.Name)
		}
	}
}

func TestNotReadyWhenRuntimeIsInvalid(t *testing.T) {
	root := initializedRepo(t)
	if err := os.Remove(filepath.Join(root, runtime.DirName, "state.yaml")); err != nil {
		t.Fatal(err)
	}

	got := buildStatus(t, root, fakeHost{installed: map[string]string{"claude": "2.0.0"}})

	if got.Ready {
		t.Error("Ready = true with a broken runtime")
	}
	if len(got.Issues) == 0 {
		t.Error("no issue explains the invalid runtime")
	}
}

func TestJSONSchemaIsStableAndDecorationFree(t *testing.T) {
	root := initializedRepo(t)
	got := buildStatus(t, root, fakeHost{installed: map[string]string{"claude": "2.0.0"}})

	data, err := json.Marshal(got)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}

	var decoded map[string]any
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	for _, key := range []string{"project", "goal", "tasks", "runtime", "providers", "orchestrator", "last_run", "ready"} {
		if _, ok := decoded[key]; !ok {
			t.Errorf("JSON is missing the %q field", key)
		}
	}

	project, ok := decoded["project"].(map[string]any)
	if !ok {
		t.Fatal("project is not an object")
	}
	for _, key := range []string{"name", "id", "lifecycle", "phase", "milestone", "sprint"} {
		if _, ok := project[key]; !ok {
			t.Errorf("project JSON is missing %q", key)
		}
	}

	for _, symbol := range []string{"✓", "✗", "\033["} {
		if strings.Contains(string(data), symbol) {
			t.Errorf("JSON output contains decoration %q", symbol)
		}
	}
}

// providerCheckerCount guards the assumption that status reuses the doctor's
// provider registry rather than detecting engines itself.
func TestProvidersComeFromTheDoctorRegistry(t *testing.T) {
	root := initializedRepo(t)
	got := buildStatus(t, root, fakeHost{})

	if len(got.Providers) != len(doctor.ProviderCheckers(fakeHost{})) {
		t.Errorf("status reports %d providers, doctor knows %d",
			len(got.Providers), len(doctor.ProviderCheckers(fakeHost{})))
	}
}
