// Purpose: Verify menus use localized labels while keeping settings, identifiers and text literal.
// Pattern: Simulated terminal integration tests.
// Usage: go test ./internal/tui/session -run TestLocalized.
// Related: internal/tui/session/render_menu.go, internal/tui/session/model_form_setup.go, internal/tui/locale/locale.go.
package session

import (
	"strings"
	"testing"

	"github.com/keonho-kim/meca/internal/tui/locale"
)

func TestLocalizedLabelsPreserveLiteralModelAndDraft(t *testing.T) {
	a := screenFixture(t)
	a.language = locale.Korean
	a.connection.selection.Model = "Thinking"
	a.compose.editor.Set("Thinking ON / OFF")
	a.render()
	if got := screenLine(a.screen, 24-a.footerRows, 80); !strings.Contains(got, "Thinking") {
		t.Fatal(got)
	}
	if a.compose.editor.String() != "Thinking ON / OFF" {
		t.Fatal("draft translated")
	}

}

func TestLocalizedCommandSearch(t *testing.T) {
	for _, test := range []struct {
		lang        locale.Language
		query, want string
	}{
		{locale.Korean, "!추론", "!model"},
		{locale.English, "!thinking", "!model"},
		{locale.Korean, "!파일", "!dir"},
		{locale.English, "!browse", "!dir"},
	} {
		a := screenFixture(t)
		a.language = test.lang
		a.compose.editor.Set(test.query)
		a.refreshHints()
		if len(a.compose.commandHints) == 0 || a.compose.commandHints[0].Name != test.want {
			t.Fatalf("%q: %+v", test.query, a.compose.commandHints)
		}
	}
}
