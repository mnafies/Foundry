package cmd

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/mnafies/foundry/internal/run"
)

func TestRunCommandHierarchyIsWired(t *testing.T) {
	out, err := execute(t, "run", "--help")
	if err != nil {
		t.Fatalf("run --help error = %v", err)
	}
	for _, sub := range []string{
		"prepare", "start", "status", "list", "show", "logs",
		"stop", "resume", "evidence", "validate", "cleanup",
	} {
		if !strings.Contains(out, sub) {
			t.Errorf("run --help missing subcommand %q:\n%s", sub, out)
		}
	}
}

func TestRunLogsAcceptsStderrShorthand(t *testing.T) {
	out, err := execute(t, "run", "logs", "--help")
	if err != nil {
		t.Fatalf("run logs --help error = %v", err)
	}
	if !strings.Contains(out, "--stderr") {
		t.Errorf("run logs --help missing --stderr shorthand:\n%s", out)
	}
	if !strings.Contains(out, "--stream") {
		t.Errorf("run logs --help missing --stream (must still be supported):\n%s", out)
	}
}

func TestRunValidateHelpDocumentsReconcile(t *testing.T) {
	out, err := execute(t, "run", "validate", "--help")
	if err != nil {
		t.Fatalf("run validate --help error = %v", err)
	}
	if !strings.Contains(out, "--reconcile") {
		t.Errorf("run validate --help missing --reconcile:\n%s", out)
	}
	if !strings.Contains(out, "rerunning the provider") {
		t.Errorf("run validate --help does not explain reconcile never reruns the provider:\n%s", out)
	}
}

func TestRunJSONExposesProcessWorkAndAcceptanceSeparately(t *testing.T) {
	exitCode := 0
	r := run.Run{
		ID:     "run_test",
		TaskID: "tsk_test",
		Status: run.StatusSucceeded,
		Execution: run.ExecutionState{
			Provider: "claude",
			ExitCode: &exitCode,
		},
		Result: run.Result{
			Outcome:            run.OutcomeInterventionRequired,
			Acceptance:         run.AcceptanceUnverified,
			InterventionReason: "Claude requested permission to write PRODUCT.md",
			ChangedFiles:       []string{},
		},
	}

	data, err := json.Marshal(runJSON(r))
	if err != nil {
		t.Fatal(err)
	}

	var decoded map[string]any
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatal(err)
	}
	runObj, ok := decoded["run"].(map[string]any)
	if !ok {
		t.Fatalf("decoded JSON has no \"run\" object: %s", data)
	}
	execution, ok := runObj["execution"].(map[string]any)
	if !ok {
		t.Fatalf("run.execution missing: %s", data)
	}
	if _, ok := execution["exit_code"]; !ok {
		t.Errorf("run.execution.exit_code missing (process outcome): %s", data)
	}
	result, ok := runObj["result"].(map[string]any)
	if !ok {
		t.Fatalf("run.result missing: %s", data)
	}
	if got := result["outcome"]; got != string(run.OutcomeInterventionRequired) {
		t.Errorf("run.result.outcome = %v, want %s (work outcome)", got, run.OutcomeInterventionRequired)
	}
	if got := result["acceptance"]; got != string(run.AcceptanceUnverified) {
		t.Errorf("run.result.acceptance = %v, want %s", got, run.AcceptanceUnverified)
	}
}

func TestJSONEffectiveStatusMatchesHumanReadableDisplayStatus(t *testing.T) {
	exitCode := 0
	r := run.Run{
		ID:        "run_test",
		TaskID:    "tsk_test",
		Status:    run.StatusSucceeded,
		Execution: run.ExecutionState{Provider: "claude", ExitCode: &exitCode},
		Result:    run.Result{Outcome: run.OutcomeInterventionRequired, Acceptance: run.AcceptanceUnverified},
	}

	humanReadable := displayStatus(r)

	data, err := json.Marshal(runJSON(r))
	if err != nil {
		t.Fatal(err)
	}
	var decoded struct {
		Run struct {
			EffectiveStatus string `json:"effective_status"`
		} `json:"run"`
	}
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatal(err)
	}

	if decoded.Run.EffectiveStatus != humanReadable {
		t.Errorf("JSON effective_status = %q, human-readable displayStatus = %q; must match", decoded.Run.EffectiveStatus, humanReadable)
	}
	if humanReadable != string(run.OutcomeInterventionRequired) {
		t.Fatalf("test setup: displayStatus = %q, want intervention_required", humanReadable)
	}
}

func TestRunPrepareHelpDocumentsExpectationOverrides(t *testing.T) {
	out, err := execute(t, "run", "prepare", "--help")
	if err != nil {
		t.Fatalf("run prepare --help error = %v", err)
	}
	for _, flag := range []string{"--expect-changes", "--allow-no-changes"} {
		if !strings.Contains(out, flag) {
			t.Errorf("run prepare --help missing %s:\n%s", flag, out)
		}
	}
}
