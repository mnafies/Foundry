package workplan

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"sort"

	"github.com/mnafies/foundry/internal/agent"
	"github.com/mnafies/foundry/internal/goal"
	"github.com/mnafies/foundry/internal/orchsync"
	"github.com/mnafies/foundry/internal/task"
)

// fingerprint hashes a deterministic textual rendering of its input. It is
// used to detect staleness, not to prove integrity: the plan carries a
// summary of what it was built from, and a changed fingerprint means the
// source has moved on since.
func fingerprint(lines []string) string {
	sort.Strings(lines)
	h := sha256.New()
	for _, line := range lines {
		h.Write([]byte(line))
		h.Write([]byte{'\n'})
	}
	return hex.EncodeToString(h.Sum(nil))
}

func goalFingerprint(g goal.Goal) string {
	return fingerprint([]string{
		fmt.Sprintf("id=%s", g.ID),
		fmt.Sprintf("status=%s", g.Status),
		fmt.Sprintf("priority=%s", g.Priority),
		fmt.Sprintf("updated_at=%s", g.UpdatedAt.UTC().Format("2006-01-02T15:04:05Z")),
	})
}

func taskFingerprint(tasks []task.Task) string {
	lines := make([]string, 0, len(tasks))
	for _, t := range tasks {
		// Content fields are hashed directly, not inferred from UpdatedAt:
		// two writes issued within the same clock tick (a real risk under a
		// coarse system clock, and always true under a frozen test clock)
		// must still be told apart by what actually changed.
		lines = append(lines, fmt.Sprintf("%s|%s|%s|%s|%v|%v|%s",
			t.ID, t.Title, t.Status, t.Priority, t.Assignment.AgentIDs, t.Dependencies.Requires,
			t.UpdatedAt.UTC().Format("2006-01-02T15:04:05Z")))
	}
	return fingerprint(lines)
}

func organizationFingerprint(agents []agent.Agent) string {
	lines := make([]string, 0, len(agents))
	for _, a := range agents {
		lines = append(lines, fmt.Sprintf("%s|%s|%s|%s", a.ID, a.Role, a.Department, a.Status))
	}
	return fingerprint(lines)
}

func orchMappingFingerprint(mappings orchsync.Mappings) string {
	lines := make([]string, 0, len(mappings.Agents))
	for _, m := range mappings.Agents {
		lines = append(lines, fmt.Sprintf("%s|%s|%s", m.FoundryAgentID, m.OrchAgentID, m.SyncStatus))
	}
	return fingerprint(lines)
}
