package cmd

import (
	"github.com/mnafies/foundry/internal/workplan"
)

func planJSON(p workplan.Plan) any {
	return struct {
		Version int           `json:"version"`
		Status  string        `json:"status"`
		Plan    workplan.Plan `json:"plan"`
	}{planResultVersion, statusFor(p.Ready()), p}
}

func planShowJSON(p workplan.Plan, stale bool) any {
	return struct {
		Version int           `json:"version"`
		Status  string        `json:"status"`
		Plan    workplan.Plan `json:"plan"`
		Stale   bool          `json:"stale"`
	}{planResultVersion, statusFor(p.Ready()), p, stale}
}

func planListJSON(service *workplan.Service, plans []workplan.Plan) any {
	type row struct {
		workplan.Plan
		Stale bool `json:"stale"`
	}
	rows := make([]row, 0, len(plans))
	for _, p := range plans {
		stale, _ := service.Stale(p)
		rows = append(rows, row{p, stale})
	}
	return struct {
		Version int    `json:"version"`
		Status  string `json:"status"`
		Plans   []row  `json:"plans"`
		Total   int    `json:"total"`
	}{planResultVersion, "success", rows, len(rows)}
}

func planValidateJSON(report workplan.ValidationReport) any {
	return struct {
		Version int              `json:"version"`
		Status  string           `json:"status"`
		Valid   bool             `json:"valid"`
		Stale   bool             `json:"stale"`
		Checks  []workplan.Check `json:"checks"`
	}{planResultVersion, statusFor(report.Valid()), report.Valid(), report.Stale, report.Checks}
}
