// Purpose: Verify mandatory reasoning shows ON and effort choices preserve server literals.
// Pattern: Virtual terminal settings tests.
// Usage: go test ./internal/tui/session -run TestNativeReasoning.
// Related: internal/tui/session/model_form_keys.go, internal/tui/session/render_model.go.
package session

import (
	"strings"
	"testing"

	"github.com/gdamore/tcell/v3"

	"github.com/keonho-kim/meca/internal/provider/connection"
	modelsettings "github.com/keonho-kim/meca/internal/tui/settings/model"
)

func TestNativeReasoningMenu(t *testing.T) {
	a := screenFixture(t)
	conn, err := connection.New(connection.Ollama, "")
	if err != nil {
		t.Fatal(err)
	}
	a.connection.selection = connection.Selection{Connection: conn, Model: "alias", Details: &connection.ModelInfo{ID: "alias", Reasoning: &connection.Reasoning{Levels: []string{"Light", "Deep"}, Default: "Light"}}}
	a.openModel()
	f := a.connection.modelForm
	line := thinkingLine(t, a)
	if strings.Contains(line, a.language.Text("DEFAULT")) || !strings.Contains(line, a.language.Text("ON")) || !strings.Contains(line, a.language.Text("OFF unavailable")) {
		t.Fatal(line)
	}
	f.Row = modelsettings.Thinking
	a.keyEvent(tcell.NewEventKey(tcell.KeyRight, "", 0))
	if f.Thinking == nil || !*f.Thinking {
		t.Fatal("mandatory ON became OFF")
	}
	f.Row = modelsettings.Effort
	a.keyEvent(tcell.NewEventKey(tcell.KeyRight, "", 0))
	if f.Effort != "Deep" || a.connection.selection.Effort() != "" {
		t.Fatal("literal native effort lost or persisted early")
	}
}
