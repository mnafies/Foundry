package template

import (
	"bytes"
	"sort"
)

// generatorPlaceholders are patterns that must never survive into a generated
// project. They are the signatures of a template that did not render: an
// unexecuted action, or a hand-written stand-in nobody replaced.
//
// Ordinary "TODO" comments are deliberately absent: a generated project is
// allowed to tell its owner what to do next.
var generatorPlaceholders = [][]byte{
	[]byte("{{ ."),
	[]byte("{{."),
	[]byte("{{-"),
	[]byte("<PROJECT_NAME>"),
	[]byte("<MODULE_PATH>"),
	[]byte("TODO_GENERATOR"),
}

// Placeholders reports which generator placeholders remain in content.
// An empty result means the file rendered completely.
func Placeholders(content []byte) []string {
	found := make(map[string]bool)
	for _, pattern := range generatorPlaceholders {
		if bytes.Contains(content, pattern) {
			found[string(pattern)] = true
		}
	}

	out := make([]string, 0, len(found))
	for pattern := range found {
		out = append(out, pattern)
	}
	sort.Strings(out)
	return out
}
