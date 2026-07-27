package provider

// Gemini describes Google's Gemini CLI.
func Gemini() Provider {
	return Provider{
		ID:          "gemini",
		Label:       "Gemini",
		Candidates:  []string{"gemini"},
		VersionArgs: []string{"--version"},
	}
}
