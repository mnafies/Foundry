package provider

// Claude describes Anthropic's Claude Code CLI.
//
// Claude Code ships both as a global npm binary and as a per-user local
// install, so both locations are probed.
func Claude() Provider {
	return Provider{
		ID:    "claude",
		Label: "Claude Code",
		Candidates: []string{
			"claude",
			userPath(".claude", "local", "claude"),
		},
		VersionArgs: []string{"--version"},
	}
}
