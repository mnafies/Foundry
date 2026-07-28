package cmd

import (
	"github.com/mnafies/foundry/internal/run"
)

type runEnvelope struct {
	Version  int      `json:"version"`
	Status   string   `json:"status"`
	Warnings []string `json:"warnings"`
}

func runEnv(warnings []string) runEnvelope {
	return runEnvelope{Version: runResultVersion, Status: "success", Warnings: nonNil(warnings)}
}

func runJSON(r run.Run) any {
	return struct {
		Version int     `json:"version"`
		Status  string  `json:"status"`
		Run     run.Run `json:"run"`
	}{runResultVersion, "success", r}
}

func runPrepareJSON(result run.PrepareResult) any {
	return struct {
		runEnvelope
		Run run.Run `json:"run"`
	}{runEnv(result.Warnings), result.Run}
}

func runStartJSON(result run.StartResult) any {
	return struct {
		runEnvelope
		Run run.Run `json:"run"`
	}{runEnv(result.Warnings), result.Run}
}

func runStatusJSON(view run.StatusView) any {
	return struct {
		Version      int     `json:"version"`
		Status       string  `json:"status"`
		Run          run.Run `json:"run"`
		ProcessAlive bool    `json:"process_alive"`
		ProcessNote  string  `json:"process_note,omitempty"`
	}{runResultVersion, "success", view.Run, view.ProcessAlive, view.ProcessNote}
}

func runListJSON(runs []run.Run) any {
	return struct {
		Version int       `json:"version"`
		Status  string    `json:"status"`
		Runs    []run.Run `json:"runs"`
		Total   int       `json:"total"`
	}{runResultVersion, "success", runs, len(runs)}
}

func runLogsJSON(result run.LogsResult) any {
	return struct {
		Version int    `json:"version"`
		Status  string `json:"status"`
		Stdout  string `json:"stdout,omitempty"`
		Stderr  string `json:"stderr,omitempty"`
	}{runResultVersion, "success", result.Stdout, result.Stderr}
}

func runStopJSON(result run.StopResult) any {
	return struct {
		runEnvelope
		Run run.Run `json:"run"`
	}{runEnv(result.Warnings), result.Run}
}

func runEvidenceJSON(evidence run.Evidence) any {
	return struct {
		Version  int          `json:"version"`
		Status   string       `json:"status"`
		Evidence run.Evidence `json:"evidence"`
	}{runResultVersion, "success", evidence}
}

func runValidateJSON(reports []run.ValidationReport, valid bool) any {
	return struct {
		Version int                    `json:"version"`
		Status  string                 `json:"status"`
		Valid   bool                   `json:"valid"`
		Reports []run.ValidationReport `json:"reports"`
	}{runResultVersion, "success", valid, reports}
}

func runCleanupJSON(result run.CleanupResult) any {
	return struct {
		runEnvelope
		Run run.Run `json:"run"`
	}{runEnv(result.Warnings), result.Run}
}
