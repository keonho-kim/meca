// Purpose: Apply BIOS-style row navigation, inline editing and Y/Shift+N/Esc save decisions.
// Pattern: Event-loop input transitions.
// Usage: The model settings page routes normalized keys here before generic menu handling.
// Related: internal/tui/session/model_form.go, internal/tui/session/model_form_setup.go, internal/tui/input/keys.go.
package session

import (
	"strings"

	"github.com/gdamore/tcell/v3"

	"github.com/keonho-kim/meca/internal/tui/input"
	modelsettings "github.com/keonho-kim/meca/internal/tui/settings/model"
)

func (a *app) modelSettingsKey(e *tcell.EventKey) {
	if a.connection.modelForm == nil {
		a.initializeModelForm()
	}
	f := a.connection.modelForm
	if f.Confirm {
		switch confirmationKey(e) {
		case confirmEdit:
			f.Confirm = false
		case confirmAccept:
			a.saveModelForm()
		case confirmReject:
			a.closeModelForm()
			a.page, a.status = "chat", ""
		}
		return
	}
	if e.Key() == tcell.KeyEnter && !a.work.state.agent() && !a.work.state.stopping() {
		if a.menuInput.String() == ":q" {
			a.closeModelForm()
			a.page = "chat"
			return
		}
		f.AcceptHint()
		f.ReadRoute()
		f.Confirm, f.Editing, f.Hints = true, false, nil
		a.menuInput.Set("")
		return
	}
	if a.work.state.active() {
		if e.Key() == tcell.KeyEscape && !a.work.state.agent() && a.work.cancel != nil {
			a.work.state.stop()
			a.work.cancel()
			return
		}
		if !f.Catalog || !f.Editing || f.Row != modelsettings.Name {
			return
		}
	}
	if e.Key() == tcell.KeyEscape {
		if f.Details {
			f.Details = false
			return
		}
		if f.Editing {
			f.ReadRoute()
			f.Editing = false
			f.Hints = nil
			return
		}
		a.closeModelForm()
		a.page = "chat"
		return
	}
	if f.Editing && f.Row == modelsettings.Name && len(f.Hints) > 0 {
		switch e.Key() {
		case tcell.KeyUp:
			f.Hint = max(0, f.Hint-1)
			return
		case tcell.KeyDown:
			f.Hint = min(len(f.Hints)-1, f.Hint+1)
			return
		case tcell.KeyTab:
			if e.Modifiers()&tcell.ModShift != 0 {
				break
			}
			f.AcceptHint()
			return
		}
	}
	switch e.Key() {
	case tcell.KeyPgUp, tcell.KeyPgDn:
		if f.Details {
			if e.Key() == tcell.KeyPgUp {
				f.DetailsOffset = max(0, f.DetailsOffset-8)
			} else {
				f.DetailsOffset += 8
			}
		}
	case tcell.KeyUp, tcell.KeyDown, tcell.KeyTab, tcell.KeyBacktab:
		delta := 1
		if e.Key() == tcell.KeyUp || e.Key() == tcell.KeyBacktab || (e.Key() == tcell.KeyTab && e.Modifiers()&tcell.ModShift != 0) {
			delta = -1
		}
		wasModel := f.Row == modelsettings.Name && f.Editing
		f.Move(delta)
		if wasModel && f.Prepared == nil && strings.TrimSpace(f.Name.String()) != "" {
			a.queryModelForm(f.ModelID())
		}
	case tcell.KeyRight, tcell.KeyLeft:
		if f.Editing {
			input.EditKey(f.Editor(), e)
			return
		}
		direction := 1
		if e.Key() == tcell.KeyLeft {
			direction = -1
		}
		a.changeModelRow(direction)
	default:
		if f.Editing {
			if f.Edit(e) {
				a.status = ""
			}
			return
		}
		if strings.HasPrefix(e.Str(), "!") || strings.HasPrefix(e.Str(), ":") || a.menuInput.String() != "" {
			input.EditKey(&a.menuInput, e)
		}
	}
}

func (a *app) refreshModelHints() {
	if a.connection.modelForm != nil && a.page == "model" {
		a.connection.modelForm.RefreshHints()
	}
}

func (a *app) changeModelRow(direction int) {
	f := a.connection.modelForm
	action, notice := f.Change(direction)
	if notice != "" {
		a.status = a.language.Text(notice)
		return
	}
	switch action {
	case modelsettings.ListModels:
		a.queryModelForm("")
	case modelsettings.InspectModel:
		a.queryModelForm(f.ModelID())
	case modelsettings.DiagnoseConnection:
		selected := f.Selection()
		if selected.Connection.ID != a.connection.selection.Connection.ID || selected.Model != a.connection.selection.Model || f.ControlsChanged || f.KeyChanged {
			a.status = a.language.Text("Save these settings before running diagnostics")
			return
		}
		a.diagnoseModel()
	}
}
