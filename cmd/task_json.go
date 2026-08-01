package cmd

import (
	"github.com/mnafies/foundry/internal/delivery"
	"github.com/mnafies/foundry/internal/run"
	"github.com/mnafies/foundry/internal/task"
)

type taskEnvelope struct {
	Version  int      `json:"version"`
	Status   string   `json:"status"`
	Warnings []string `json:"warnings"`
}

func taskEnv(warnings []string) taskEnvelope {
	return taskEnvelope{Version: taskResultVersion, Status: "success", Warnings: nonNil(warnings)}
}

func taskJSON(t task.Task) any {
	return struct {
		Version int       `json:"version"`
		Status  string    `json:"status"`
		Task    task.Task `json:"task"`
	}{taskResultVersion, "success", t}
}

func taskCreateJSON(result task.CreateResult) any {
	return struct {
		taskEnvelope
		Task task.Task `json:"task"`
		File string    `json:"file"`
	}{taskEnv(result.Warnings), result.Task, result.File}
}

func taskListJSON(tasks []task.Task) any {
	return struct {
		Version int         `json:"version"`
		Status  string      `json:"status"`
		Tasks   []task.Task `json:"tasks"`
		Total   int         `json:"total"`
	}{taskResultVersion, "success", tasks, len(tasks)}
}

func taskShowJSON(result task.ShowResult, runs []run.Run, deliveries []delivery.Delivery) any {
	recommendation := ""
	if len(runs) > 0 {
		recommendation = runRecommendation(runs[0])
	}
	recommendedDelivery := ""
	if len(deliveries) > 0 {
		recommendedDelivery = deliveryRecommendation(deliveries[0])
	}
	return struct {
		Version                    int                 `json:"version"`
		Status                     string              `json:"status"`
		Task                       task.Task           `json:"task"`
		Ready                      bool                `json:"ready"`
		Reasons                    []string            `json:"blocked_reasons,omitempty"`
		Runs                       []run.Run           `json:"runs,omitempty"`
		RecommendedRunCommand      string              `json:"recommended_run_command,omitempty"`
		Deliveries                 []delivery.Delivery `json:"deliveries,omitempty"`
		RecommendedDeliveryCommand string              `json:"recommended_delivery_command,omitempty"`
	}{
		taskResultVersion, "success", result.Task, result.Ready, result.Reasons,
		runs, recommendation, deliveries, recommendedDelivery,
	}
}

func taskUpdateJSON(result task.UpdateResult) any {
	return struct {
		taskEnvelope
		Task    task.Task `json:"task"`
		Changes []string  `json:"changes"`
	}{taskEnv(result.Warnings), result.Task, nonNil(result.Changes)}
}

func taskAssignJSON(result task.AssignResult) any {
	return struct {
		taskEnvelope
		Task task.Task `json:"task"`
	}{taskEnv(result.Warnings), result.Task}
}

func taskUnassignJSON(result task.UnassignResult) any {
	return struct {
		taskEnvelope
		Task task.Task `json:"task"`
	}{taskEnv(result.Warnings), result.Task}
}

func taskStartJSON(result task.StartResult) any {
	return struct {
		taskEnvelope
		Task task.Task `json:"task"`
	}{taskEnv(result.Warnings), result.Task}
}

func taskCompleteJSON(result task.CompleteResult) any {
	return struct {
		taskEnvelope
		Task task.Task `json:"task"`
	}{taskEnv(result.Warnings), result.Task}
}

func taskCancelJSON(result task.CancelResult) any {
	return struct {
		taskEnvelope
		Task              task.Task   `json:"task"`
		BlockedDependents []task.Task `json:"blocked_dependents,omitempty"`
	}{taskEnv(result.Warnings), result.Task, result.BlockedDependents}
}

func taskValidateJSON(report task.ValidationReport) any {
	return struct {
		Version int          `json:"version"`
		Status  string       `json:"status"`
		Valid   bool         `json:"valid"`
		Checks  []task.Check `json:"checks"`
	}{taskResultVersion, statusFor(report.Valid()), report.Valid(), report.Checks}
}

func taskGraphJSON(graph task.Graph) any {
	return struct {
		Version int        `json:"version"`
		Status  string     `json:"status"`
		Graph   task.Graph `json:"graph"`
	}{taskResultVersion, statusFor(graph.Cycle == ""), graph}
}
