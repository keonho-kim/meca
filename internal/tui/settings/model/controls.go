// Purpose: Apply model setting value changes and field edits before any connection I/O.
// Pattern: Settings state transitions with explicit I/O intents.
// Usage: The session dispatches returned lookup/diagnostic actions using its owned worker.
// Related: internal/tui/settings/model/form.go, internal/tui/session/model_form_keys.go.
package model

import (
	"slices"

	"github.com/gdamore/tcell/v3"
	"github.com/keonho-kim/meca/internal/provider/connection"
	"github.com/keonho-kim/meca/internal/tui/input"
)

type ControlAction uint8

const (
	NoAction ControlAction = iota
	ListModels
	InspectModel
	DiagnoseConnection
)

func (f *Form) Edit(e *tcell.EventKey) bool {
	editor := f.Editor()
	if editor == nil {
		return false
	}
	before := editor.Revision()
	input.EditKey(editor, e)
	clearedKey := f.Row == Credential && (e.Key() == tcell.KeyCtrlU || e.Key() == tcell.KeyBackspace || e.Key() == tcell.KeyDelete)
	changed := editor.Revision() != before || clearedKey
	if changed {
		if f.Row == Credential {
			f.KeyChanged = true
		}
		f.Invalidate(f.Row != Name)
	}
	f.RefreshHints()
	return changed
}

// Hosted chat effort levels select a reasoning mode. Other providers may retain
// an effort preference independently while thinking is disabled.
func (f *Form) effortEnablesThinking() bool {
	kind := connection.Providers()[f.Provider].Kind
	return kind == connection.OpenAI || kind == connection.Gemini || kind == connection.Claude
}

func (f *Form) NeedsInspection() bool {
	if f.Prepared != nil || f.ModelID() == "" {
		return false
	}
	return !f.effortEnablesThinking() || !f.Options().Enabled()
}

func (f *Form) Change(direction int) (ControlAction, string) {
	options := f.Options()
	switch f.Row {
	case Provider:
		providers := connection.Providers()
		f.Provider = (f.Provider + direction + len(providers)) % len(providers)
		f.Endpoint.Set(providers[f.Provider].Endpoint)
		f.Name.Set("")
		f.route = 0
		f.Credential.Set("")
		f.KeyChanged = true
		f.Invalidate(true)
	case Routing:
		f.route = (f.route + direction + len(routes)) % len(routes)
		f.Revision++
		// A route change keeps model controls but needs a new request binding.
		if f.Client != nil {
			f.Client.Close()
			f.Client = nil
		}
	case Endpoint, Credential, Name:
		if direction < 0 {
			return NoAction, ""
		}
		f.Editing = true
		if f.Row == Name {
			f.RefreshHints()
			return ListModels, ""
		}
	case Thinking:
		if f.NeedsInspection() {
			return InspectModel, ""
		}
		values := []bool{}
		if options.Enabled() {
			values = append(values, true)
		}
		if options.Off {
			values = append(values, false)
		}
		if len(values) == 0 {
			return NoAction, "Thinking ON/OFF control is unavailable or unverified for this model"
		}
		index := -1
		if f.Thinking != nil {
			index = slices.Index(values, *f.Thinking)
		}
		if index < 0 && direction < 0 {
			index = 0
		}
		value := values[(index+direction+len(values))%len(values)]
		f.Thinking, f.ControlsChanged = &value, true
		if !value && f.effortEnablesThinking() {
			f.Effort = ""
		}
	case Effort:
		if f.NeedsInspection() {
			return InspectModel, ""
		}
		if len(options.Levels) == 0 {
			return NoAction, "Thinking effort is unavailable for this connection"
		}
		index := slices.Index(options.Levels, f.Effort)
		if index < 0 && direction < 0 {
			index = 0
		}
		f.Effort = options.Levels[(index+direction+len(options.Levels))%len(options.Levels)]
		if f.Thinking == nil || f.effortEnablesThinking() {
			f.Thinking = new(true)
		}
		f.ControlsChanged = true
	case Destination:
		f.Global = !f.Global
	case Information:
		f.Details = !f.Details
	case Diagnostic:
		return DiagnoseConnection, ""
	}
	return NoAction, ""
}
