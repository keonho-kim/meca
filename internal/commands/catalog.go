// Purpose: Own local command names and ranked search over names and descriptions.
// Pattern: Simple Module (fixed command catalog).
// Usage: The parser owns command names; terminal and API clients localize English descriptions.
// Related: internal/commands/parse.go, internal/tui/session/hints.go, internal/commands/catalog_test.go.
package commands

import (
	"strings"

	"github.com/keonho-kim/meca/internal/searchmatch"
)

type Suggestion struct{ Name, Description string }

var catalog = []struct {
	name, description string
	kind              Kind
}{
	{"!model", "Select model · Thinking settings", Model},
	{"!language", "Interface language", Language},
	{"!dir", "Browse files", Directory},
	{"!new", "New session", NewSession},
	{"!quit", "Exit application", Exit},
	{"!mode", "Choose execution mode", Mode},
	{"!config", "Session and runtime information", Config},
	{"!usage", "Tokens & cost", Usage},
	{"!skills", "Skills · descriptions · instructions", Skills},
	{compactCommand, "Compact conversation context", Compact},
	{"!mcp", "MCP servers", MCP},
}

func Suggestions(input string, describe func(string) string) []Suggestion {
	if !strings.HasPrefix(input, "!") {
		return nil
	}
	query := strings.ToLower(strings.TrimPrefix(input, "!"))
	for _, command := range catalog {
		if command.name == "!"+query {
			return []Suggestion{{command.name, describe(command.description)}}
		}
	}
	var matches []Suggestion
	// Preserve short command prefixes as the first Enter choice, then include
	// substring and description matches in the fixed catalog order.
	for _, prefixPass := range []bool{true, false} {
		for _, command := range catalog {
			description := describe(command.description)
			name := strings.TrimPrefix(command.name, "!")
			prefix := strings.HasPrefix(name, query)
			if prefix != prefixPass {
				continue
			}
			if prefix || strings.Contains(name, query) || strings.Contains(strings.ToLower(description), query) {
				matches = append(matches, Suggestion{command.name, description})
			}
		}
	}
	if len(matches) == 0 && query != "" {
		for _, command := range catalog {
			if searchmatch.Subsequence(query, strings.TrimPrefix(command.name, "!")) {
				matches = append(matches, Suggestion{command.name, describe(command.description)})
			}
		}
	}
	return matches
}
