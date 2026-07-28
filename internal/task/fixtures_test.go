package task

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/mnafies/foundry/internal/agent"
	"github.com/mnafies/foundry/internal/clock"
	"github.com/mnafies/foundry/internal/goal"
	"github.com/mnafies/foundry/internal/id"
	"github.com/mnafies/foundry/internal/organization"
	"github.com/mnafies/foundry/internal/role"
	"github.com/mnafies/foundry/internal/runtime"
)

var testTime = time.Date(2026, 7, 28, 9, 0, 0, 0, time.UTC)

// sharedIDs is one counter shared by every service constructed in this
// package's tests, so two services writing to the same memory file never
// mint colliding mem_ IDs from independent fresh counters.
var sharedIDs = id.Sequence()

type fakeExec struct{}

func (fakeExec) LookPath(string) (string, error) { return "", errors.New("not found") }
func (fakeExec) Output(context.Context, string, ...string) (string, error) {
	return "", errors.New("not found")
}

// testProject creates a repository with an initialized Foundry runtime.
func testProject(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	resolved, err := filepath.EvalSymlinks(root)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(resolved, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := runtime.Init(context.Background(), resolved, runtime.Options{
		Clock: clock.Fixed(testTime), IDs: sharedIDs, Exec: fakeExec{},
	}); err != nil {
		t.Fatal(err)
	}
	return resolved
}

func newTestService(root string) *Service {
	return NewService(root, Options{Clock: clock.Fixed(testTime), IDs: sharedIDs})
}

// orgFixture founds an organization and hires a small, fixed roster.
type orgFixture struct {
	Backend  agent.Agent
	QA       agent.Agent
	Reviewer agent.Agent
}

func withOrg(t *testing.T, root string) orgFixture {
	t.Helper()
	orgService := organization.NewService(root, organization.Options{
		Clock: clock.Fixed(testTime), IDs: sharedIDs, Exec: fakeExec{},
	})
	if _, err := orgService.Init(context.Background(), organization.InitOptions{}); err != nil {
		t.Fatalf("org Init() error = %v", err)
	}

	hire := func(roleKey string) agent.Agent {
		result, err := orgService.Hire(context.Background(), organization.HireOptions{Role: roleKey, Provider: "shell"})
		if err != nil {
			t.Fatalf("Hire(%s) error = %v", roleKey, err)
		}
		return result.Agent
	}

	return orgFixture{
		Backend:  hire(role.KeyBackend),
		QA:       hire(role.KeyQA),
		Reviewer: hire(role.KeyReviewer),
	}
}

func withGoal(t *testing.T, root, title string) goal.Goal {
	t.Helper()
	service := goal.NewService(root, goal.Options{Clock: clock.Fixed(testTime), IDs: sharedIDs})
	result, err := service.Create(goal.CreateOptions{Title: title})
	if err != nil {
		t.Fatalf("goal Create() error = %v", err)
	}
	return result.Goal
}

func create(t *testing.T, service *Service, opts CreateOptions) CreateResult {
	t.Helper()
	result, err := service.Create(opts)
	if err != nil {
		t.Fatalf("Create(%+v) error = %v", opts, err)
	}
	return result
}
