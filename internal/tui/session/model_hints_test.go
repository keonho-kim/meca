// Purpose: Verify model-field partial search, candidate filling and literal paste within the settings page.
// Pattern: Virtual terminal editing tests.
// Usage: go test ./internal/tui/session -run TestModelHints.
// Related: internal/tui/session/model_form_keys.go, internal/tui/session/paste.go.
package session

import (
	"testing"

	"github.com/gdamore/tcell/v3"

	modelsettings "github.com/keonho-kim/meca/internal/tui/settings/model"
)

func TestModelHintsFilterSelectAndClose(t *testing.T) {
	a := screenFixture(t)
	a.openModel()
	f := a.connection.modelForm
	f.Row, f.Editing = modelsettings.Name, true
	f.Models = []string{"Qwen3.8-27B", "Qwen-3.8-180B", "Gemma-4-31B"}
	a.runes("3.8")
	if len(f.Hints) != 2 {
		t.Fatal(f.Hints)
	}
	a.press(tcell.KeyDown, tcell.KeyEnter)
	if f.Name.String() != "Qwen-3.8-180B" || f.Editing || a.work.state.active() || a.connection.selection.Model != "" {
		t.Fatal("Enter did not only fill the model field")
	}
	a.press(tcell.KeyEnter)
	if !f.Confirm || a.work.state.active() {
		t.Fatal("Enter should ask to save rather than connect")
	}
}

func TestModelHintsPasteDoesNotSave(t *testing.T) {
	a := screenFixture(t)
	a.openModel()
	f := a.connection.modelForm
	f.Row, f.Editing = modelsettings.Name, true
	f.Models = []string{"one", "two"}
	a.pasteBoundary(true)
	a.runes("custom/model")
	a.press(tcell.KeyEnter)
	a.pasteBoundary(false)
	if a.work.state.active() || f.Confirm || f.Name.String() != "custom/model" || len(f.Hints) != 0 {
		t.Fatal("paste submitted settings")
	}
	a.press(tcell.KeyEscape)
	if a.page != "model" || f.Editing || f.Name.String() != "custom/model" {
		t.Fatal("Esc lost draft model")
	}
}

func TestModelTabMovesWithoutApplyingCandidate(t *testing.T) {
	a := screenFixture(t)
	a.openModel()
	f := a.connection.modelForm
	f.Row, f.Editing = modelsettings.Name, true
	f.Models = []string{"first", "second"}
	f.RefreshHints()
	a.press(tcell.KeyTab)
	if f.Row == modelsettings.Name || f.Confirm || f.Name.String() != "" {
		t.Fatal("Tab accepted a model or entered save confirmation")
	}
}
