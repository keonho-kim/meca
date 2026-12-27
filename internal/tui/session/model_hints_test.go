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
	a.keyEvent(tcell.NewEventKey(tcell.KeyRune, "3.8", 0))
	if len(f.Hints) != 2 {
		t.Fatal(f.Hints)
	}
	a.keyEvent(tcell.NewEventKey(tcell.KeyDown, "", 0))
	a.keyEvent(tcell.NewEventKey(tcell.KeyEnter, "", 0))
	if f.Name.String() != "Qwen-3.8-180B" || f.Editing || a.work.state.active() || a.connection.selection.Model != "" {
		t.Fatal("Enter did not only fill the model field")
	}
	a.keyEvent(tcell.NewEventKey(tcell.KeyEnter, "", 0))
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
	a.keyEvent(tcell.NewEventKey(tcell.KeyRune, "custom/model", 0))
	a.keyEvent(tcell.NewEventKey(tcell.KeyEnter, "", 0))
	a.pasteBoundary(false)
	if a.work.state.active() || f.Confirm || f.Name.String() != "custom/model" || len(f.Hints) != 0 {
		t.Fatal("paste submitted settings")
	}
	a.keyEvent(tcell.NewEventKey(tcell.KeyEscape, "", 0))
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
	a.keyEvent(tcell.NewEventKey(tcell.KeyTab, "", 0))
	if f.Row == modelsettings.Name || f.Confirm || f.Name.String() != "" {
		t.Fatal("Tab accepted a model or entered save confirmation")
	}
}
