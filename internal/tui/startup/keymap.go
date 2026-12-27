// Purpose: Show actions available in the active conversation picker state.
// Pattern: Focus-specific keyboard projection.
// Usage: Select reserves these rows before rendering the table.
// Related: internal/tui/startup/resume.go, internal/tui/view/keymap.go.
package startup

import (
	"github.com/keonho-kim/meca/internal/tui/locale"
	"github.com/keonho-kim/meca/internal/tui/view"
)

func pickerKeys(lang locale.Language, actions Catalog, selected, searching, renaming, branching bool) []view.Shortcut {
	keys := []view.Shortcut{{Key: "Ctrl+C", Label: "Exit"}, {Key: "Esc", Label: "Cancel"}}
	switch {
	case renaming:
		keys = append(keys, view.Shortcut{Key: "Enter", Label: "Save"})
	case branching:
		keys = append(keys, view.Shortcut{Key: "Enter", Label: "Branch"}, view.Shortcut{Key: "↑/↓", Label: "Select"})
	default:
		keys = append(keys, view.Shortcut{Key: "Enter", Label: "Select"}, view.Shortcut{Key: "↑/↓", Label: "Select"})
		if actions.Scope != nil {
			keys = append(keys, view.Shortcut{Key: "Tab", Label: "Switch projects"})
		}
		if actions.Find != nil && !searching {
			keys = append(keys, view.Shortcut{Key: "/", Label: "Search"})
		}
		if selected && actions.Save != nil {
			keys = append(keys, view.Shortcut{Key: "Ctrl+R", Label: "Rename"}, view.Shortcut{Key: "Ctrl+P", Label: "Pin"})
		}
		if selected && actions.Branch != nil {
			keys = append(keys, view.Shortcut{Key: "Ctrl+B", Label: "Branch"})
		}
	}
	for i := range keys {
		keys[i].Label = lang.Text(keys[i].Label)
	}
	return keys
}
