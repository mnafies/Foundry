package generator

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/mnafies/foundry/internal/exec"
)

// goTestOutput is what "go test ./..." prints when it is killed part-way: the
// packages that already passed, and nothing about the ones that had not
// finished. Reporting the head of this is how the original defect hid a
// timeout behind a wall of successes.
const goTestOutput = `?   	example.com/securelens/cmd/api	[no test files]
ok  	example.com/securelens/internal/app	0.412s
ok  	example.com/securelens/internal/config	0.233s
ok  	example.com/securelens/internal/health	0.198s
ok  	example.com/securelens/internal/healthcheck	0.301s
--- FAIL: TestRunShutsDownGracefully (15.00s)
    server_test.go:57: Run() did not return after cancellation
FAIL	example.com/securelens/internal/server	15.021s
FAIL`

func TestDescribeFailureLeadsWithTheFailureMode(t *testing.T) {
	timedOut := &exec.CommandError{
		Command:  "go -C /tmp/staging test ./...",
		Timeout:  5 * time.Second,
		TimedOut: true,
		ExitCode: -1,
		Output:   goTestOutput,
	}

	detail := describeFailure("Go tests", goTestOutput, timedOut)

	// The terminating cause comes first, not the packages that passed.
	if !strings.HasPrefix(detail, "go -C /tmp/staging test ./...: timed out after 5s") {
		t.Errorf("detail does not lead with the timeout:\n%s", detail)
	}
	if !strings.Contains(detail, "exceeded its budget") {
		t.Errorf("detail does not explain the timeout:\n%s", detail)
	}
	if !strings.Contains(detail, "Go tests") {
		t.Errorf("detail does not name the stage:\n%s", detail)
	}
}

// Go prints the useful failure near the end, so the tail is what must survive
// truncation.
func TestDescribeFailureKeepsTheOutputTail(t *testing.T) {
	failed := &exec.CommandError{
		Command:  "go -C /tmp/staging test ./...",
		ExitCode: 1,
		Output:   goTestOutput,
	}

	detail := describeFailure("Go tests", goTestOutput, failed)

	for _, want := range []string{
		"exit status 1",
		"--- FAIL: TestRunShutsDownGracefully",
		"server_test.go:57",
	} {
		if !strings.Contains(detail, want) {
			t.Errorf("detail lost %q:\n%s", want, detail)
		}
	}
}

func TestOutputTailDropsTheHeadNotTheTail(t *testing.T) {
	lines := make([]string, 0, MaxOutputLines+10)
	for i := 0; i < MaxOutputLines+10; i++ {
		lines = append(lines, fmt.Sprintf("line %d", i))
	}
	lines = append(lines, "the actual failure")

	tail := outputTail(strings.Join(lines, "\n"))

	if !strings.Contains(tail, "the actual failure") {
		t.Errorf("the tail was dropped:\n%s", tail)
	}
	if strings.Contains(tail, "line 0") {
		t.Errorf("the head was kept instead of dropped:\n%s", tail)
	}
	if !strings.Contains(tail, "earlier lines omitted") {
		t.Errorf("truncation was not reported:\n%s", tail)
	}
}

// A command that ran and failed must read differently from one that was
// killed: the fix is different in each case.
func TestDescribeFailureDistinguishesTimeoutFromRealFailure(t *testing.T) {
	real := describeFailure("Go tests", goTestOutput, &exec.CommandError{
		Command: "go test ./...", ExitCode: 1, Output: goTestOutput,
	})
	timeout := describeFailure("Go tests", goTestOutput, &exec.CommandError{
		Command: "go test ./...", Timeout: time.Minute, TimedOut: true, ExitCode: -1, Output: goTestOutput,
	})

	if strings.Contains(real, "timed out") {
		t.Errorf("a real failure reads as a timeout:\n%s", real)
	}
	if !strings.Contains(timeout, "timed out") {
		t.Errorf("a timeout does not say so:\n%s", timeout)
	}
	if real == timeout {
		t.Error("the two failure modes are indistinguishable")
	}
}

func TestDescribeFailureSurvivesEmptyOutput(t *testing.T) {
	detail := describeFailure("Go build", "", errors.New("exec: \"go\": executable file not found"))

	if !strings.Contains(detail, "executable file not found") {
		t.Errorf("detail = %q", detail)
	}
	if detail == "" {
		t.Error("an empty detail explains nothing")
	}
}

// The stage budgets must be large enough for a cold Go build cache. A cold
// "go test ./..." on the generated project takes tens of seconds; the
// executor's probe-sized default is what broke this.
func TestStageTimeoutsAreSizedForColdBuilds(t *testing.T) {
	if TestTimeout <= exec.DefaultTimeout {
		t.Errorf("TestTimeout (%v) is not larger than the probe default (%v)", TestTimeout, exec.DefaultTimeout)
	}
	budgets := map[string]time.Duration{
		"build": BuildTimeout,
		"vet":   VetTimeout,
		"test":  TestTimeout,
	}
	for name, budget := range budgets {
		if budget < time.Minute {
			t.Errorf("%s budget is %v; a cold build cache needs minutes, not seconds", name, budget)
		}
	}
	if TestTimeout < BuildTimeout {
		t.Error("testing builds and then runs, so it needs at least the build budget")
	}
}

// Each stage must get its own deadline: a slow build must not consume the
// test stage's budget.
func TestStagesReceiveIndependentDeadlines(t *testing.T) {
	recorder := &deadlineRecorder{}

	for i := 0; i < 3; i++ {
		if _, err := runStage(context.Background(), recorder, 42*time.Second, "go", "version"); err != nil {
			t.Fatalf("stage %d: %v", i+1, err)
		}
	}

	if len(recorder.deadlines) != 3 {
		t.Fatalf("recorded %d deadlines, want 3", len(recorder.deadlines))
	}
	for i, deadline := range recorder.deadlines {
		remaining := time.Until(deadline)
		if remaining < 40*time.Second {
			t.Errorf("stage %d started with only %v left; the budget is being shared", i+1, remaining)
		}
	}
}

// A stage that finishes inside its budget succeeds, however slow it is.
func TestSlowStageWithinBudgetSucceeds(t *testing.T) {
	slow := &delayedExecutor{delay: 300 * time.Millisecond}

	out, err := runStage(context.Background(), slow, 30*time.Second, "go", "test", "./...")

	if err != nil {
		t.Fatalf("a 300ms command failed inside a 30s budget: %v", err)
	}
	if out != "ok" {
		t.Errorf("output = %q", out)
	}
}

// deadlineRecorder captures the deadline each stage is given.
type deadlineRecorder struct {
	deadlines []time.Time
}

func (r *deadlineRecorder) LookPath(string) (string, error) { return "/fake/bin/go", nil }

func (r *deadlineRecorder) Output(ctx context.Context, _ string, _ ...string) (string, error) {
	deadline, ok := ctx.Deadline()
	if !ok {
		return "", errors.New("stage ran without a deadline")
	}
	r.deadlines = append(r.deadlines, deadline)
	return "", nil
}

// delayedExecutor simulates a command that takes real time to finish.
type delayedExecutor struct {
	delay time.Duration
}

func (d *delayedExecutor) LookPath(string) (string, error) { return "/fake/bin/go", nil }

func (d *delayedExecutor) Output(ctx context.Context, _ string, _ ...string) (string, error) {
	select {
	case <-time.After(d.delay):
		return "ok", nil
	case <-ctx.Done():
		return "", ctx.Err()
	}
}
