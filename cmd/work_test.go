package cmd

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// workOrgProject gives a test a repository with a runtime, an organization,
// and one hired agent per role needed by the work-management tests. The
// shell provider needs no installed AI tool, so these tests run anywhere.
func workOrgProject(t *testing.T) string {
	t.Helper()
	root := orgProject(t)
	if out, err := execute(t, "org", "init"); err != nil {
		t.Fatalf("org init error = %v\n%s", err, out)
	}
	if out, err := execute(t, "org", "hire", "backend", "--provider", "shell", "--slug", "backend-engineer"); err != nil {
		t.Fatalf("hire backend error = %v\n%s", err, out)
	}
	if out, err := execute(t, "org", "hire", "reviewer", "--provider", "shell", "--slug", "code-reviewer"); err != nil {
		t.Fatalf("hire reviewer error = %v\n%s", err, out)
	}
	return root
}

func TestGoalTaskPlanHelpIsWired(t *testing.T) {
	for _, args := range [][]string{{"goal", "--help"}, {"task", "--help"}, {"plan", "--help"}} {
		out, err := execute(t, args...)
		if err != nil {
			t.Fatalf("%v error = %v", args, err)
		}
		if !strings.Contains(out, "Usage:") {
			t.Errorf("%v output missing usage:\n%s", args, out)
		}
	}

	out, err := execute(t, "task", "dependency", "--help")
	if err != nil {
		t.Fatalf("task dependency --help error = %v", err)
	}
	for _, want := range []string{"add", "remove", "list", "graph", "validate"} {
		if !strings.Contains(out, want) {
			t.Errorf("task dependency help missing %q:\n%s", want, out)
		}
	}

	out, err = execute(t, "task", "review", "--help")
	if err != nil {
		t.Fatalf("task review --help error = %v", err)
	}
	for _, want := range []string{"request", "approve", "reject"} {
		if !strings.Contains(out, want) {
			t.Errorf("task review help missing %q:\n%s", want, out)
		}
	}
}

func TestGoalCreateListShowUpdateCloseWorkflow(t *testing.T) {
	orgProject(t)

	out, err := execute(t, "goal", "create", "--title", "Build SecureLens MVP", "--priority", "high")
	if err != nil {
		t.Fatalf("goal create error = %v\n%s", err, out)
	}
	if !strings.Contains(out, "Goal Created") {
		t.Errorf("output = %q", out)
	}

	list, err := execute(t, "goal", "list")
	if err != nil {
		t.Fatalf("goal list error = %v\n%s", err, list)
	}
	if !strings.Contains(list, "Build SecureLens MVP") {
		t.Errorf("list output = %q", list)
	}

	show, err := execute(t, "goal", "show", "build-securelens-mvp")
	if err != nil {
		t.Fatalf("goal show error = %v\n%s", err, show)
	}
	if !strings.Contains(show, "Build SecureLens MVP") {
		t.Errorf("show output = %q", show)
	}

	update, err := execute(t, "goal", "update", "build-securelens-mvp", "--priority", "critical")
	if err != nil {
		t.Fatalf("goal update error = %v\n%s", err, update)
	}
	if !strings.Contains(update, "Goal Updated") {
		t.Errorf("update output = %q", update)
	}

	closeOut, err := execute(t, "goal", "close", "build-securelens-mvp", "--status", "cancelled")
	if err != nil {
		t.Fatalf("goal close error = %v\n%s", err, closeOut)
	}
	if !strings.Contains(closeOut, "cancelled") {
		t.Errorf("close output = %q", closeOut)
	}
}

func TestGoalValidateCommand(t *testing.T) {
	orgProject(t)
	execute(t, "goal", "create", "--title", "Goal")

	out, err := execute(t, "goal", "validate")
	if err != nil {
		t.Fatalf("goal validate error = %v\n%s", err, out)
	}
	if !strings.Contains(out, "Goals Valid") {
		t.Errorf("output = %q", out)
	}
}

func TestTaskFullLifecycleThroughCLI(t *testing.T) {
	workOrgProject(t)
	execute(t, "goal", "create", "--title", "Build SecureLens MVP")

	create, err := execute(t, "task", "create",
		"--goal", "build-securelens-mvp",
		"--title", "Implement repository scanning API",
		"--type", "feature",
		"--assignee", "backend-engineer",
		"--acceptance-criterion", "endpoint exists",
		"--no-review",
	)
	if err != nil {
		t.Fatalf("task create error = %v\n%s", err, create)
	}
	if !strings.Contains(create, "Task Created") {
		t.Errorf("output = %q", create)
	}

	list, err := execute(t, "task", "list")
	if err != nil {
		t.Fatalf("task list error = %v\n%s", err, list)
	}
	if !strings.Contains(list, "Implement repository scanning API") {
		t.Errorf("list output = %q", list)
	}

	start, err := execute(t, "task", "start", "implement-repository-scanning-api")
	if err != nil {
		t.Fatalf("task start error = %v\n%s", err, start)
	}

	complete, err := execute(t, "task", "complete", "implement-repository-scanning-api",
		"--summary", "shipped", "--accept")
	if err != nil {
		t.Fatalf("task complete error = %v\n%s", err, complete)
	}
	if !strings.Contains(complete, "completed") {
		t.Errorf("complete output = %q", complete)
	}
}

func TestTaskDependencyAddGraphAndValidate(t *testing.T) {
	workOrgProject(t)
	execute(t, "goal", "create", "--title", "Build SecureLens MVP")
	execute(t, "task", "create", "--goal", "build-securelens-mvp", "--title", "Define scope", "--type", "product", "--no-review")
	execute(t, "task", "create", "--goal", "build-securelens-mvp", "--title", "Implement API", "--type", "feature", "--no-review")

	depOut, err := execute(t, "task", "dependency", "add", "implement-api", "--depends-on", "define-scope")
	if err != nil {
		t.Fatalf("dependency add error = %v\n%s", err, depOut)
	}

	graph, err := execute(t, "task", "dependency", "graph")
	if err != nil {
		t.Fatalf("dependency graph error = %v\n%s", err, graph)
	}
	// The root prints bare; its dependent is indented beneath it with a
	// box-drawing connector — asserting the exact shape catches a renderer
	// that gets the data right but the indentation wrong.
	wantLines := []string{"Define scope", "└── Implement API"}
	for _, want := range wantLines {
		if !strings.Contains(graph, want) {
			t.Errorf("graph output = %q, want a line containing %q", graph, want)
		}
	}

	validate, err := execute(t, "task", "dependency", "validate")
	if err != nil {
		t.Fatalf("dependency validate error = %v\n%s", err, validate)
	}
	if !strings.Contains(validate, "Valid") {
		t.Errorf("validate output = %q", validate)
	}
}

func TestTaskReviewRequestApproveThroughCLI(t *testing.T) {
	workOrgProject(t)
	execute(t, "goal", "create", "--title", "Build SecureLens MVP")
	execute(t, "task", "create",
		"--goal", "build-securelens-mvp", "--title", "Reviewed task",
		"--assignee", "backend-engineer", "--reviewer", "code-reviewer",
	)
	execute(t, "task", "start", "reviewed-task")

	requestOut, err := execute(t, "task", "review", "request", "reviewed-task")
	if err != nil {
		t.Fatalf("review request error = %v\n%s", err, requestOut)
	}

	approveOut, err := execute(t, "task", "review", "approve", "reviewed-task", "--summary", "looks good")
	if err != nil {
		t.Fatalf("review approve error = %v\n%s", err, approveOut)
	}

	completeOut, err := execute(t, "task", "complete", "reviewed-task", "--summary", "done")
	if err != nil {
		t.Fatalf("task complete error = %v\n%s", err, completeOut)
	}
	if !strings.Contains(completeOut, "completed") {
		t.Errorf("complete output = %q", completeOut)
	}
}

func TestTaskValidateCommand(t *testing.T) {
	workOrgProject(t)
	execute(t, "goal", "create", "--title", "Goal")
	execute(t, "task", "create", "--goal", "goal", "--title", "Task", "--no-review")

	out, err := execute(t, "task", "validate")
	if err != nil {
		t.Fatalf("task validate error = %v\n%s", err, out)
	}
	if !strings.Contains(out, "Tasks Valid") {
		t.Errorf("output = %q", out)
	}
}

func TestPlanCreateShowListValidate(t *testing.T) {
	root := workOrgProject(t)
	execute(t, "goal", "create", "--title", "Build SecureLens MVP")
	execute(t, "task", "create", "--goal", "build-securelens-mvp", "--title", "Define scope",
		"--type", "product", "--no-review", "--assignee", "backend-engineer")

	create, err := execute(t, "plan", "create", "--goal", "build-securelens-mvp")
	if err != nil {
		t.Fatalf("plan create error = %v\n%s", err, create)
	}
	if !strings.Contains(create, "Plan Ready") {
		t.Errorf("create output = %q", create)
	}

	show, err := execute(t, "plan", "show", "latest")
	if err != nil {
		t.Fatalf("plan show error = %v\n%s", err, show)
	}
	if !strings.Contains(show, "Define scope") {
		t.Errorf("show output = %q", show)
	}

	list, err := execute(t, "plan", "list")
	if err != nil {
		t.Fatalf("plan list error = %v\n%s", err, list)
	}
	if !strings.Contains(list, "Build SecureLens MVP") {
		t.Errorf("list output = %q", list)
	}

	validate, err := execute(t, "plan", "validate", "latest")
	if err != nil {
		t.Fatalf("plan validate error = %v\n%s", err, validate)
	}
	if !strings.Contains(validate, "Plan Valid") {
		t.Errorf("validate output = %q", validate)
	}
	_ = root
}

func TestPlanExportFormatsAndOverwriteProtection(t *testing.T) {
	root := workOrgProject(t)
	execute(t, "goal", "create", "--title", "Build SecureLens MVP")
	execute(t, "task", "create", "--goal", "build-securelens-mvp", "--title", "Define scope",
		"--type", "product", "--no-review", "--assignee", "backend-engineer")
	execute(t, "plan", "create", "--goal", "build-securelens-mvp")

	for _, format := range []string{"markdown", "json", "yaml", "orch"} {
		out, err := execute(t, "plan", "export", "latest", "--format", format)
		if err != nil {
			t.Fatalf("export %s error = %v\n%s", format, err, out)
		}
		if out == "" {
			t.Errorf("export %s produced no output", format)
		}
	}

	path := filepath.Join(root, "plan.md")
	if _, err := execute(t, "plan", "export", "latest", "--format", "markdown", "--output", path); err != nil {
		t.Fatalf("export to file error = %v", err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("exported file missing: %v", err)
	}

	if _, err := execute(t, "plan", "export", "latest", "--format", "markdown", "--output", path); err == nil {
		t.Error("expected an error re-exporting to an existing file without --force")
	}
	if _, err := execute(t, "plan", "export", "latest", "--format", "markdown", "--output", path, "--force"); err != nil {
		t.Errorf("--force export error = %v", err)
	}
}

func TestGoalTaskPlanJSONOutputsAreJSONOnly(t *testing.T) {
	workOrgProject(t)
	execute(t, "goal", "create", "--title", "Build SecureLens MVP")
	execute(t, "task", "create", "--goal", "build-securelens-mvp", "--title", "Task", "--no-review")
	execute(t, "plan", "create", "--goal", "build-securelens-mvp")

	cases := [][]string{
		{"goal", "list", "--json"},
		{"goal", "show", "build-securelens-mvp", "--json"},
		{"goal", "validate", "--json"},
		{"task", "list", "--json"},
		{"task", "show", "task", "--json"},
		{"task", "validate", "--json"},
		{"task", "dependency", "graph", "--json"},
		{"plan", "show", "latest", "--json"},
		{"plan", "list", "--json"},
	}
	for _, args := range cases {
		out, err := execute(t, args...)
		if err != nil {
			t.Fatalf("%v error = %v\n%s", args, err, out)
		}
		var decoded map[string]any
		if err := json.Unmarshal([]byte(out), &decoded); err != nil {
			t.Fatalf("%v output is not valid JSON: %v\n%s", args, err, out)
		}
		for _, decoration := range []string{"✓", "✗", "\033[", "---"} {
			if strings.Contains(out, decoration) {
				t.Errorf("%v JSON contains decoration %q", args, decoration)
			}
		}
	}
}

func TestInvalidGoalTaskCommandsReturnActionableErrors(t *testing.T) {
	orgProject(t)

	if _, err := execute(t, "goal", "show", "no-such-goal"); err == nil {
		t.Error("expected an error showing a nonexistent goal")
	}
	if _, err := execute(t, "task", "show", "no-such-task"); err == nil {
		t.Error("expected an error showing a nonexistent task")
	}
	if _, err := execute(t, "plan", "show", "pln_missing"); err == nil {
		t.Error("expected an error showing a nonexistent plan")
	}
}

func TestStatusIncludesWorkSection(t *testing.T) {
	workOrgProject(t)
	execute(t, "goal", "create", "--title", "Build SecureLens MVP")
	execute(t, "task", "create", "--goal", "build-securelens-mvp", "--title", "Task", "--no-review")

	out, err := execute(t, "status")
	if err != nil {
		t.Fatalf("status error = %v\n%s", err, out)
	}
	if !strings.Contains(out, "Work") {
		t.Errorf("status output missing Work section:\n%s", out)
	}
}

func TestResumeIncludesGoalsAndActiveWork(t *testing.T) {
	workOrgProject(t)
	execute(t, "goal", "create", "--title", "Build SecureLens MVP")
	execute(t, "task", "create", "--goal", "build-securelens-mvp", "--title", "Task", "--no-review",
		"--assignee", "backend-engineer")
	execute(t, "task", "start", "task")

	out, err := execute(t, "resume", "--format", "markdown")
	if err != nil {
		t.Fatalf("resume error = %v\n%s", err, out)
	}
	if !strings.Contains(out, "Build SecureLens MVP") {
		t.Errorf("resume output missing the goal:\n%s", out)
	}
	if !strings.Contains(out, "Active Work") {
		t.Errorf("resume output missing Active Work section:\n%s", out)
	}
}

// A task that is merely "assigned" (not yet started) must still surface in
// the briefing's Active Work section — otherwise a session sees no work at
// all right after "foundry task assign", before anyone runs "task start".
func TestResumeIncludesAssignedNotYetStartedTasks(t *testing.T) {
	workOrgProject(t)
	execute(t, "goal", "create", "--title", "Build SecureLens MVP")
	execute(t, "task", "create", "--goal", "build-securelens-mvp", "--title", "Assigned Task", "--no-review",
		"--assignee", "backend-engineer")

	out, err := execute(t, "resume", "--format", "markdown")
	if err != nil {
		t.Fatalf("resume error = %v\n%s", err, out)
	}
	if !strings.Contains(out, "Assigned Task") {
		t.Errorf("resume output missing the assigned-but-not-started task:\n%s", out)
	}
}
