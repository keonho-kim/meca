// Purpose: Describe only the model form's currently executable navigation, editing and save actions.
// Pattern: Presentation projection.
// Usage: screenShortcuts delegates the single-screen model settings hints here.
// Related: internal/tui/session/model_form_keys.go, internal/tui/view/keymap.go.
package session

import (
	"github.com/keonho-kim/meca/internal/commands"
	modelsettings "github.com/keonho-kim/meca/internal/tui/settings/model"
	"github.com/keonho-kim/meca/internal/tui/view"
)

func (a *app) modelSettingsShortcuts() []view.Shortcut {
	keys := []view.Shortcut{{Key: "Ctrl+C", Label: "Exit"}}
	f := a.connection.modelForm
	if a.menuInput.String() == ":q" {
		return append(keys, view.Shortcut{Key: "Enter", Label: "Back"}, view.Shortcut{Key: "Esc", Label: "Cancel"})
	}
	if command, err := commands.Parse(a.menuInput.String()); err == nil && (command.Kind == commands.Exit || command.Kind == commands.NewSession) {
		return append(keys, view.Shortcut{Key: "Enter", Label: a.commandEnterLabel(command.Kind)}, view.Shortcut{Key: "Esc", Label: "Cancel"})
	}
	if f != nil && f.Confirm {
		return settingsConfirmationShortcuts()
	}
	if a.work.state.active() && (f == nil || !f.Catalog || !f.Editing || f.Row != modelsettings.Name) {
		if !a.work.state.agent() && !a.work.state.stopping() {
			keys = append(keys, view.Shortcut{Key: "Enter", Label: "Review save"})
		}
		return append(keys, view.Shortcut{Key: "Esc", Label: "Cancel connection"})
	}
	if f != nil && f.Editing {
		move, enter := "Move", "Review save"
		escape := "Finish editing"
		if a.work.state.active() {
			escape = "Cancel lookup"
		}
		if f.Row == modelsettings.Name && len(f.Hints) > 0 {
			move, enter = "Select", "Insert"
		}
		return append(keys, view.Shortcut{Key: "↑/↓", Label: move}, view.Shortcut{Key: "Tab/Shift+Tab", Label: "Move"}, view.Shortcut{Key: "Enter", Label: enter}, view.Shortcut{Key: "Ctrl+U", Label: "Clear field"}, view.Shortcut{Key: "Esc", Label: escape})
	}
	keys = append(keys, view.Shortcut{Key: "↑/↓", Label: "Move"}, view.Shortcut{Key: "Tab/Shift+Tab", Label: "Move"}, view.Shortcut{Key: "Enter", Label: "Review save"}, view.Shortcut{Key: "Esc", Label: "Close"})
	if f == nil {
		return keys
	}
	if f.Details {
		keys = append(keys, view.Shortcut{Key: "PgUp/PgDn", Label: "Model information"})
	}
	label, previous := "", false
	switch f.Row {
	case modelsettings.Endpoint, modelsettings.Credential, modelsettings.Name:
		label = "Input"
	case modelsettings.Provider, modelsettings.Routing, modelsettings.Destination:
		label, previous = "Next value", true
	case modelsettings.Thinking, modelsettings.Effort:
		if f.NeedsInspection() {
			label = "Inspect model"
			break
		}
		options := f.Options()
		count := len(options.Levels)
		if f.Row == modelsettings.Thinking {
			count = 0
			if options.Enabled() {
				count++
			}
			if options.Off {
				count++
			}
		}
		if count > 1 || count == 1 && f.Row == modelsettings.Thinking && f.Thinking == nil {
			label, previous = "Next value", true
		} else if count == 1 && f.Row == modelsettings.Effort {
			label = "Select"
		}
	case modelsettings.Information:
		label = "Open"
		if f.Details {
			label = "Close"
		}
	case modelsettings.Diagnostic:
		next := f.Selection()
		if a.connection.client != nil && next.Connection.ID == a.connection.selection.Connection.ID && next.Model == a.connection.selection.Model && !f.ControlsChanged && !f.KeyChanged {
			label = "Run"
		}
	}
	if label != "" {
		keys = append(keys, view.Shortcut{Key: "→", Label: label})
	}
	if previous {
		keys = append(keys, view.Shortcut{Key: "←", Label: "Previous value"})
	}
	return keys
}
