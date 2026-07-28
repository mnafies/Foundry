package cmd

import (
	"github.com/mnafies/foundry/internal/goal"
	"github.com/mnafies/foundry/internal/task"
)

type goalEnvelope struct {
	Version  int      `json:"version"`
	Status   string   `json:"status"`
	Warnings []string `json:"warnings"`
}

func goalEnv(warnings []string) goalEnvelope {
	return goalEnvelope{Version: goalResultVersion, Status: "success", Warnings: nonNil(warnings)}
}

func goalCreateJSON(result goal.CreateResult) any {
	return struct {
		goalEnvelope
		Goal goal.Goal `json:"goal"`
		File string    `json:"file"`
	}{goalEnv(result.Warnings), result.Goal, result.File}
}

func goalListJSON(goals []goal.Goal, taskSvc *task.Service) any {
	type row struct {
		goal.Goal
		TaskCount int `json:"task_count"`
		Completed int `json:"completed_tasks"`
	}
	rows := make([]row, 0, len(goals))
	for _, g := range goals {
		tasks, _ := taskSvc.Repository().ByGoal(g.ID)
		completed := 0
		for _, t := range tasks {
			if t.Status == task.StatusCompleted {
				completed++
			}
		}
		rows = append(rows, row{g, len(tasks), completed})
	}
	return struct {
		Version int    `json:"version"`
		Status  string `json:"status"`
		Goals   []row  `json:"goals"`
		Total   int    `json:"total"`
	}{goalResultVersion, "success", rows, len(rows)}
}

func goalShowJSON(g goal.Goal, tasks []task.Task) any {
	return struct {
		Version int         `json:"version"`
		Status  string      `json:"status"`
		Goal    goal.Goal   `json:"goal"`
		Tasks   []task.Task `json:"tasks"`
	}{goalResultVersion, "success", g, tasks}
}

func goalUpdateJSON(result goal.UpdateResult) any {
	return struct {
		goalEnvelope
		Goal    goal.Goal `json:"goal"`
		Changes []string  `json:"changes"`
	}{goalEnv(result.Warnings), result.Goal, nonNil(result.Changes)}
}

func goalCloseJSON(result goal.CloseResult) any {
	return struct {
		goalEnvelope
		Goal       goal.Goal `json:"goal"`
		Unfinished int       `json:"unfinished_tasks"`
	}{goalEnv(result.Warnings), result.Goal, result.Unfinished}
}

func goalValidateJSON(report goal.ValidationReport) any {
	return struct {
		Version int          `json:"version"`
		Status  string       `json:"status"`
		Valid   bool         `json:"valid"`
		Checks  []goal.Check `json:"checks"`
	}{goalResultVersion, statusFor(report.Valid()), report.Valid(), report.Checks}
}
