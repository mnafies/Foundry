package cmd

import (
	"github.com/mnafies/foundry/internal/delivery"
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

// runEntry embeds a Run with its EffectiveStatus alongside it — the exact
// same resolver every human-readable display and resume-eligibility check
// uses, so a JSON consumer can never read a "status" here that disagrees
// with what "foundry run show"/"run status" print for the same run.
type runEntry struct {
	run.Run
	EffectiveStatus string `json:"effective_status"`
}

func withEffectiveStatus(r run.Run) runEntry {
	return runEntry{Run: r, EffectiveStatus: run.EffectiveStatus(r)}
}

func runJSON(r run.Run) any {
	return struct {
		Version int      `json:"version"`
		Status  string   `json:"status"`
		Run     runEntry `json:"run"`
	}{runResultVersion, "success", withEffectiveStatus(r)}
}

func runShowJSON(r run.Run, deliveries []delivery.Delivery) any {
	return struct {
		Version    int                 `json:"version"`
		Status     string              `json:"status"`
		Run        runEntry            `json:"run"`
		Deliveries []delivery.Delivery `json:"deliveries,omitempty"`
	}{runResultVersion, "success", withEffectiveStatus(r), deliveries}
}

func runPrepareJSON(result run.PrepareResult) any {
	return struct {
		runEnvelope
		Run runEntry `json:"run"`
	}{runEnv(result.Warnings), withEffectiveStatus(result.Run)}
}

func runStartJSON(result run.StartResult) any {
	return struct {
		runEnvelope
		Run runEntry `json:"run"`
	}{runEnv(result.Warnings), withEffectiveStatus(result.Run)}
}

func runStatusJSON(view run.StatusView) any {
	return struct {
		Version      int      `json:"version"`
		Status       string   `json:"status"`
		Run          runEntry `json:"run"`
		ProcessAlive bool     `json:"process_alive"`
		ProcessNote  string   `json:"process_note,omitempty"`
	}{runResultVersion, "success", withEffectiveStatus(view.Run), view.ProcessAlive, view.ProcessNote}
}

func runListJSON(runs []run.Run) any {
	entries := make([]runEntry, len(runs))
	for i, r := range runs {
		entries[i] = withEffectiveStatus(r)
	}
	return struct {
		Version int        `json:"version"`
		Status  string     `json:"status"`
		Runs    []runEntry `json:"runs"`
		Total   int        `json:"total"`
	}{runResultVersion, "success", entries, len(entries)}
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
		Run runEntry `json:"run"`
	}{runEnv(result.Warnings), withEffectiveStatus(result.Run)}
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
		Run runEntry `json:"run"`
	}{runEnv(result.Warnings), withEffectiveStatus(result.Run)}
}
