package workplan

import (
	"encoding/json"
	"fmt"

	"gopkg.in/yaml.v3"
)

// Format selects an export rendering.
type Format string

// Supported export formats.
const (
	FormatMarkdown Format = "markdown"
	FormatJSON     Format = "json"
	FormatYAML     Format = "yaml"
	FormatORCH     Format = "orch"
)

// Formats lists every supported export format.
func Formats() []Format { return []Format{FormatMarkdown, FormatJSON, FormatYAML, FormatORCH} }

// ParseFormat validates a format value.
func ParseFormat(value string) (Format, error) {
	for _, f := range Formats() {
		if Format(value) == f {
			return f, nil
		}
	}
	return "", fmt.Errorf("%w: %q", ErrUnsupportedFormat, value)
}

// AgentMapping is one Foundry agent's mapping onto ORCH, for the orch export
// format. A Foundry agent with no ORCH mapping still appears, with an empty
// OrchAgentID — the export is honest about what is and is not wired up
// rather than silently dropping the work item.
type AgentMapping struct {
	OrchAgentID string
}

// ORCHDocument is the "orch" export format: a portable, ORCH-ready execution
// specification. Producing it never touches ORCH — it is data for something
// else to read, and Foundry stops at handing it over.
type ORCHDocument struct {
	Version   int            `json:"version" yaml:"version"`
	Source    string         `json:"source" yaml:"source"`
	ProjectID string         `json:"project_id" yaml:"project_id"`
	PlanID    string         `json:"plan_id" yaml:"plan_id"`
	WorkItems []ORCHWorkItem `json:"work_items" yaml:"work_items"`
}

// ORCHWorkItem is one task rendered for ORCH consumption.
type ORCHWorkItem struct {
	TaskID       string           `json:"task_id" yaml:"task_id"`
	Title        string           `json:"title" yaml:"title"`
	AgentMapping ORCHAgentMapping `json:"agent_mapping,omitempty" yaml:"agent_mapping,omitempty"`
	Provider     string           `json:"provider,omitempty" yaml:"provider,omitempty"`
	Dependencies []string         `json:"dependencies,omitempty" yaml:"dependencies,omitempty"`
}

// ORCHAgentMapping links a Foundry agent to its ORCH counterpart.
type ORCHAgentMapping struct {
	FoundryAgentID string `json:"foundry_agent_id" yaml:"foundry_agent_id"`
	OrchAgentID    string `json:"orch_agent_id,omitempty" yaml:"orch_agent_id,omitempty"`
}

// Export renders a plan in the requested format. names and orchMappings may
// be nil; a nil map simply means every ID renders as itself / unmapped.
func Export(p Plan, goalTitle, projectID string, format Format, names AgentNames, orchMappings map[string]AgentMapping) (string, error) {
	switch format {
	case FormatMarkdown:
		return RenderMarkdown(p, goalTitle, names), nil
	case FormatJSON:
		data, err := json.MarshalIndent(p, "", "  ")
		if err != nil {
			return "", err
		}
		return string(data) + "\n", nil
	case FormatYAML:
		data, err := yaml.Marshal(p)
		if err != nil {
			return "", err
		}
		return string(data), nil
	case FormatORCH:
		doc := ORCHDocument{Version: 1, Source: "foundry", ProjectID: projectID, PlanID: p.ID}
		for _, wave := range p.Waves {
			for _, t := range wave.Tasks {
				item := ORCHWorkItem{TaskID: t.TaskID, Title: t.Title, Provider: t.Provider}
				if len(t.AssignedAgents) > 0 {
					fid := t.AssignedAgents[0]
					mapping := ORCHAgentMapping{FoundryAgentID: fid}
					if orchMappings != nil {
						if m, ok := orchMappings[fid]; ok {
							mapping.OrchAgentID = m.OrchAgentID
						}
					}
					item.AgentMapping = mapping
				}
				doc.WorkItems = append(doc.WorkItems, item)
			}
		}
		data, err := yaml.Marshal(doc)
		if err != nil {
			return "", err
		}
		return string(data), nil
	default:
		return "", fmt.Errorf("%w: %q", ErrUnsupportedFormat, format)
	}
}
