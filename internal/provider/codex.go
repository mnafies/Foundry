package provider

// Codex describes OpenAI's Codex CLI.
func Codex() Provider {
	return Provider{
		ID:          "codex",
		Label:       "Codex",
		Candidates:  []string{"codex"},
		VersionArgs: []string{"--version"},
	}
}
