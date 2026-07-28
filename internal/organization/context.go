package organization

import (
	"fmt"
	"strings"

	"github.com/mnafies/foundry/internal/agent"
	"github.com/mnafies/foundry/internal/runtime"
	"github.com/mnafies/foundry/internal/storage"
)

// The markers that delimit the section Foundry manages inside
// .foundry/context/current.md.
//
// The context document belongs to the operator. Rather than rewriting it —
// which would eventually destroy something someone wrote by hand — Foundry
// owns exactly the block between these markers, and nothing else. Text before
// and after is copied through untouched, and a document with no markers simply
// gains the block at the end.
const (
	contextBegin = "<!-- foundry:organization:begin -->"
	contextEnd   = "<!-- foundry:organization:end -->"
)

// updateContext refreshes the managed organization section of the project's
// current context.
//
// Failures are warnings, never fatal: the organization change has already
// happened, and the briefing can be regenerated at any time from
// "foundry resume".
func (s *Service) updateContext(rt *runtime.Runtime, warnings *[]string) {
	if rt == nil || rt.Paths.Context == "" {
		return
	}

	snapshot, err := s.Load()
	if err != nil {
		s.warn(warnings, "context not updated: "+describe(err))
		return
	}

	existing, err := storage.ReadText(rt.Paths.Context)
	if err != nil {
		s.warn(warnings, "context not updated: "+describe(err))
		return
	}

	updated := ApplyContextSection(existing, ContextSection(snapshot))
	if updated == existing {
		return
	}
	if err := storage.WriteText(rt.Paths.Context, updated); err != nil {
		s.warn(warnings, "context not updated: "+err.Error())
	}
}

func (s *Service) warn(warnings *[]string, message string) {
	if warnings != nil {
		*warnings = append(*warnings, message)
	}
}

// ContextSection renders the managed block describing the organization.
func ContextSection(snapshot Snapshot) string {
	var out strings.Builder

	out.WriteString(contextBegin + "\n\n## AI Organization\n\n")
	fmt.Fprintf(&out, "- Organization: %s\n", snapshot.Organization.Organization.Name)

	active := snapshot.ActiveAgents()
	fmt.Fprintf(&out, "- Active agents: %d\n", len(active))
	fmt.Fprintf(&out, "- Review required: %s\n", yesNo(snapshot.Organization.Policies.RequireReview))

	if len(active) == 0 {
		out.WriteString("- No engineers hired yet. Run `foundry org hire <role>`.\n")
	} else {
		out.WriteString("\n")
		for _, a := range active {
			fmt.Fprintf(&out, "- %s — %s (%s)\n", a.Name, a.Provider.Display(), a.Role)
		}
	}

	out.WriteString("\n" + contextEnd)
	return out.String()
}

// ApplyContextSection replaces the managed block in a document, or appends it
// when the document has none. Everything outside the markers is preserved
// exactly.
func ApplyContextSection(document, section string) string {
	start := strings.Index(document, contextBegin)
	end := strings.Index(document, contextEnd)

	if start >= 0 && end > start {
		before := document[:start]
		after := document[end+len(contextEnd):]
		return before + section + after
	}

	trimmed := strings.TrimRight(document, "\n")
	if trimmed == "" {
		return section + "\n"
	}
	return trimmed + "\n\n" + section + "\n"
}

// ContextSummary is the one-line organization description used where a full
// section would be too much.
func ContextSummary(snapshot Snapshot) string {
	active := len(snapshot.ActiveAgents())
	if active == 0 {
		return fmt.Sprintf("%s — no engineers hired yet", snapshot.Organization.Organization.Name)
	}
	return fmt.Sprintf("%s — %d active engineer(s)", snapshot.Organization.Organization.Name, active)
}

// ProviderCounts summarises how work is distributed across providers, in
// deterministic order.
func ProviderCounts(agents []agent.Agent) map[agent.Provider]int {
	counts := make(map[agent.Provider]int, len(agents))
	for _, a := range agents {
		counts[a.Provider]++
	}
	return counts
}

func yesNo(value bool) string {
	if value {
		return "yes"
	}
	return "no"
}
