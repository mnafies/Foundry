package resume

import (
	"fmt"
	"strings"

	"github.com/mnafies/foundry/internal/run"
	"github.com/mnafies/foundry/internal/runtime"
)

// MaxExecutionItems caps how many runs a briefing lists in detail.
const MaxExecutionItems = 5

// ExecutionItem is one run worth surfacing in a session's briefing.
type ExecutionItem struct {
	RunID          string `json:"run_id"`
	TaskID         string `json:"task_id"`
	Status         string `json:"status"`
	RequiredAction string `json:"required_action,omitempty"`
}

// Execution is the controlled-execution runs a session should know about: a
// prepared run waiting for approval, or a stopped/failed run that needs a
// decision. It never carries full logs — only enough to point a session at
// "foundry run show <id>" for the rest.
type Execution struct {
	Initialized bool            `json:"initialized"`
	Items       []ExecutionItem `json:"items,omitempty"`
}

// describeExecution gathers the run briefing section. An absent run store
// degrades to Execution{}, never an error: controlled execution is optional.
func describeExecution(rt *runtime.Runtime) Execution {
	service := run.NewService(rt.Layout.Root, run.Options{})
	initialized, err := service.Initialized()
	if err != nil || !initialized {
		return Execution{}
	}

	runs, err := service.List(run.ListFilter{})
	if err != nil {
		return Execution{Initialized: true}
	}

	exec := Execution{Initialized: true}
	for _, r := range runs {
		var action string
		displayStatus := string(r.Status)
		switch {
		case r.Status == run.StatusPrepared:
			action = fmt.Sprintf("Review and, if appropriate, run: foundry run start %s --approve", r.ID)
		case r.Status == run.StatusFailed, r.Status == run.StatusTimedOut:
			action = fmt.Sprintf("Review the failure, then either resume (foundry run resume %s --approve) or investigate its evidence.", r.ID)
		case r.Status == run.StatusStopped:
			action = fmt.Sprintf("Decide whether to resume: foundry run resume %s --approve", r.ID)
		case r.Status == run.StatusSucceeded && r.Result.Outcome == run.OutcomeInterventionRequired:
			displayStatus = string(run.OutcomeInterventionRequired)
			action = fmt.Sprintf("Provider needs a human (%s); then: foundry run resume %s --approve", r.Result.InterventionReason, r.ID)
		case r.Status == run.StatusSucceeded && r.Result.Outcome == run.OutcomeNoChanges:
			displayStatus = string(run.OutcomeNoChanges)
			action = fmt.Sprintf("No repository change was produced; review, then: foundry run resume %s --approve", r.ID)
		default:
			continue
		}
		if len(exec.Items) >= MaxExecutionItems {
			break
		}
		exec.Items = append(exec.Items, ExecutionItem{
			RunID: r.ID, TaskID: r.TaskID, Status: displayStatus, RequiredAction: action,
		})
	}
	return exec
}

// executionMarkdown renders the Execution section for the Markdown briefing.
func executionMarkdown(e Execution) string {
	if !e.Initialized || len(e.Items) == 0 {
		return ""
	}
	var out strings.Builder
	out.WriteString("\n## Execution\n\n")
	for _, item := range e.Items {
		fmt.Fprintf(&out, "- %s (task %s) is %s — %s\n", item.RunID, item.TaskID, item.Status, item.RequiredAction)
	}
	return out.String()
}

// writeExecutionTerminal renders the Execution section into the terminal
// briefing.
func writeExecutionTerminal(out *strings.Builder, e Execution) {
	if !e.Initialized || len(e.Items) == 0 {
		return
	}
	section(out, "Execution")
	for _, item := range e.Items {
		fmt.Fprintf(out, "%s (task %s) is %s — %s\n", item.RunID, item.TaskID, item.Status, item.RequiredAction)
	}
}
