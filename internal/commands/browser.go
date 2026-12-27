// Purpose: Share TUI commands with the browser and expose its language menu.
// Pattern: Pure command projection.
// Usage: Native commandCatalog/parseInput feed browser completion and action dispatch.
// Related: internal/commands/catalog.go, internal/commands/parse.go.
package commands

import (
	"strings"

	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	"github.com/keonho-kim/meca/internal/diagnostics/fault"
)

var browserLanguage = Suggestion{"!language", "Interface language"}

func BrowserCatalog() []Suggestion {
	var values []Suggestion
	for _, value := range catalog {
		if value.kind != NewSession && value.kind != Exit {
			values = append(values, Suggestion{value.name, value.description})
		}
	}
	return append(values, browserLanguage)
}

func BrowserInput(text string) (string, string, error) {
	if len(text) <= MaxInputBytes && strings.TrimSpace(text) == browserLanguage.Name {
		return browserLanguage.Name[1:], "", nil
	}
	c, err := Parse(text)
	if err != nil {
		return "", "", err
	}
	if c.Kind == Message {
		return "message", c.Argument, nil
	}
	if c.Kind == Empty {
		return "empty", "", nil
	}
	for _, value := range catalog {
		if value.kind == c.Kind && c.Kind != NewSession && c.Kind != Exit {
			return value.name[1:], c.Argument, nil
		}
	}
	return "", "", fault.New(diag.InvalidArgument, diag.UICommandUnavailable)
}
