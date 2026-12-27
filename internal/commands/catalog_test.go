// Purpose: Verify the terminal and browser expose the correct commands and dispatch each selection.
// Pattern: Public command and ranked search contracts.
// Usage: go test ./internal/commands -run TestCommand.
// Related: internal/commands/catalog.go, internal/commands/browser.go, internal/commands/parse.go.
package commands

import "testing"

func describeCommand(description string) string { return description }

func TestCommandCatalog(t *testing.T) {
	supported := map[string]Kind{
		"!mcp": MCP, "!model": Model, "!dir": Directory, "!new": NewSession,
		"!quit": Exit, "!mode": Mode, "!config": Config, "!usage": Usage, "!skills": Skills, "!compact": Compact,
	}
	visible := map[string]bool{"!language": true}
	for _, suggestion := range Suggestions("!", describeCommand) {
		name := suggestion.Name
		command, err := Parse(name)
		want, ok := supported[name]
		if !ok || err != nil || command.Kind != want || command.Argument != "" || suggestion.Description == "" {
			t.Fatalf("invalid or duplicate command %q: %+v, %v", name, command, err)
		}
		delete(supported, name)
		if want == NewSession || want == Exit {
			if _, _, err := BrowserInput(name); err == nil {
				t.Errorf("browser accepted terminal command %q", name)
			}
		} else {
			visible[name] = true
		}
	}
	if len(supported) != 0 {
		t.Errorf("missing commands: %v", supported)
	}
	for _, suggestion := range BrowserCatalog() {
		name := suggestion.Name
		action, argument, err := BrowserInput(" " + name + " ")
		if !visible[name] || suggestion.Description == "" || err != nil || action != name[1:] || argument != "" {
			t.Fatalf("invalid or duplicate browser command %q: %q %q %v", name, action, argument, err)
		}
		delete(visible, name)
	}
	if len(visible) != 0 {
		t.Errorf("missing browser commands: %v", visible)
	}
}

func TestCommandSearch(t *testing.T) {
	for query, want := range map[string]string{
		"!d": "!dir", "!odel": "!model", "!runtime": "!config", "!mdl": "!model",
	} {
		if got := Suggestions(query, describeCommand); len(got) == 0 || got[0].Name != want {
			t.Errorf("first suggestion for %q should be %q, got %v", query, want, got)
		}
	}
	if got := Suggestions("!model", describeCommand); len(got) != 1 || got[0].Name != "!model" {
		t.Fatalf("exact command did not resolve uniquely: %v", got)
	}
}
