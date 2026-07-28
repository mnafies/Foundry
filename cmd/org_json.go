package cmd

import (
	"github.com/mnafies/foundry/internal/agent"
	"github.com/mnafies/foundry/internal/organization"
	"github.com/mnafies/foundry/internal/orgchart"
)

// The org commands share one JSON envelope: a schema version, a status, the
// organization it concerns, and the payload for the command. Keeping the shape
// in one file makes it obvious when a command drifts from the others.

type orgEnvelope struct {
	Version      int         `json:"version"`
	Status       string      `json:"status"`
	Organization orgIdentity `json:"organization"`
	Warnings     []string    `json:"warnings"`
}

type orgIdentity struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

func identity(file organization.File) orgIdentity {
	return orgIdentity{ID: file.Organization.ID, Name: file.Organization.Name}
}

func envelope(file organization.File, warnings []string) orgEnvelope {
	if warnings == nil {
		warnings = []string{}
	}
	return orgEnvelope{
		Version:      orgResultVersion,
		Status:       "success",
		Organization: identity(file),
		Warnings:     warnings,
	}
}

func orgInitJSON(result organization.InitResult) any {
	return struct {
		orgEnvelope
		Policies  organization.Policies         `json:"policies"`
		Resources []organization.ResourceResult `json:"resources"`
		CTO       *agent.Agent                  `json:"cto,omitempty"`
	}{
		orgEnvelope: envelope(result.Organization, result.Warnings),
		Policies:    result.Organization.Policies,
		Resources:   result.Resources,
		CTO:         result.CTO,
	}
}

func orgHireJSON(result organization.HireResult) any {
	return struct {
		orgEnvelope
		Agent   agent.Agent  `json:"agent"`
		Manager *agent.Agent `json:"manager,omitempty"`
		File    string       `json:"file"`
	}{
		orgEnvelope: orgEnvelope{Version: orgResultVersion, Status: "success", Warnings: nonNil(result.Warnings)},
		Agent:       result.Agent,
		Manager:     result.Manager,
		File:        result.File,
	}
}

func orgListJSON(snapshot organization.Snapshot, agents []agent.Agent) any {
	if agents == nil {
		agents = []agent.Agent{}
	}
	return struct {
		orgEnvelope
		Agents []agent.Agent `json:"agents"`
		Active int           `json:"active"`
		Total  int           `json:"total"`
	}{
		orgEnvelope: envelope(snapshot.Organization, nil),
		Agents:      agents,
		Active:      len(snapshot.ActiveAgents()),
		Total:       len(agents),
	}
}

func orgShowJSON(detail organization.Detail) any {
	return struct {
		Version int                 `json:"version"`
		Status  string              `json:"status"`
		Detail  organization.Detail `json:"detail"`
	}{Version: orgResultVersion, Status: "success", Detail: detail}
}

func orgUpdateJSON(result organization.UpdateResult) any {
	return struct {
		orgEnvelope
		Agent   agent.Agent `json:"agent"`
		Changes []string    `json:"changes"`
	}{
		orgEnvelope: orgEnvelope{Version: orgResultVersion, Status: "success", Warnings: nonNil(result.Warnings)},
		Agent:       result.Agent,
		Changes:     nonNil(result.Changes),
	}
}

func orgFireJSON(result organization.TerminateResult) any {
	return struct {
		orgEnvelope
		Agent      agent.Agent   `json:"agent"`
		Reassigned []agent.Agent `json:"reassigned"`
	}{
		orgEnvelope: orgEnvelope{Version: orgResultVersion, Status: "success", Warnings: nonNil(result.Warnings)},
		Agent:       result.Agent,
		Reassigned:  result.Reassigned,
	}
}

func orgChartJSON(chart orgchart.Chart) any {
	return struct {
		Version int            `json:"version"`
		Status  string         `json:"status"`
		Chart   orgchart.Chart `json:"chart"`
	}{Version: orgResultVersion, Status: statusFor(chart.Cycle == ""), Chart: chart}
}

func orgValidateJSON(report organization.ValidationReport) any {
	return struct {
		Version int                  `json:"version"`
		Status  string               `json:"status"`
		Valid   bool                 `json:"valid"`
		Checks  []organization.Check `json:"checks"`
	}{
		Version: orgResultVersion,
		Status:  statusFor(report.Valid()),
		Valid:   report.Valid(),
		Checks:  report.Checks,
	}
}

func statusFor(ok bool) string {
	if ok {
		return "success"
	}
	return "invalid"
}

func nonNil(values []string) []string {
	if values == nil {
		return []string{}
	}
	return values
}
