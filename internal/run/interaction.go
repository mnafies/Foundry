package run

import "strings"

// InteractionSignal reports whether a provider's captured output indicates
// it stopped short waiting for a human, rather than completing (or failing)
// on its own.
type InteractionSignal struct {
	Detected   bool   `json:"detected"`
	Reason     string `json:"reason,omitempty"`
	Confidence string `json:"confidence,omitempty"`
}

// claudeInteractionPhrases are specific, multi-word phrases Claude Code has
// been observed to print when it stops to ask for a tool permission — never
// a bare word like "permission" alone, which appears constantly in
// unrelated, successful output (file permissions, permission-related code
// changes, etc.). Each phrase is checked case-insensitively against the
// combined stdout+stderr.
var claudeInteractionPhrases = []struct {
	phrase string
	reason string
}{
	{"i need permission", "Claude reported it needs permission to proceed"},
	{"please approve", "Claude asked for a tool call to be approved"},
	{"permission to write", "Claude requested permission to write a file"},
	{"permission denied", "Claude reported a permission denial"},
	{"tool approval required", "Claude reported a tool approval requirement"},
}

// detectInteractionRequired classifies captured provider output for signs
// execution stopped waiting on a human, rather than completing. It is
// deliberately conservative: an unknown provider, or output matching none of
// a provider's known phrases, is never flagged — a false "intervention
// required" is disruptive, but a missed one is caught by the evidence-aware
// no-changes check regardless.
func detectInteractionRequired(provider, stdout, stderr string) InteractionSignal {
	switch provider {
	case "claude":
		return detectClaudeInteraction(stdout, stderr)
	default:
		return InteractionSignal{}
	}
}

func detectClaudeInteraction(stdout, stderr string) InteractionSignal {
	combined := strings.ToLower(stdout + "\n" + stderr)
	for _, candidate := range claudeInteractionPhrases {
		if strings.Contains(combined, candidate.phrase) {
			return InteractionSignal{Detected: true, Reason: candidate.reason, Confidence: "medium"}
		}
	}
	return InteractionSignal{}
}
