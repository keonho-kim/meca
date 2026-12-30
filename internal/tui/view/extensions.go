// Purpose: Keep installation choices and !config extension states consistent.
// Pattern: Stateless terminal panel over a draft owned by the installer.
// Usage: The picker awaits no input while the installer owns persistent state.
// Related: cmd/meca/install_picker.go, internal/tui/session/session_info.go.
package view

import (
	"slices"

	"github.com/gdamore/tcell/v3"
	"github.com/keonho-kim/meca/internal/commands/extensions"
	"github.com/keonho-kim/meca/internal/locale"
	"github.com/keonho-kim/meca/internal/tools/desktop/vm"
)

func ExtensionLabel(l locale.Language, status string) string {
	switch status {
	case extensions.Installed:
		return "✓ " + l.Text("Installed")
	case extensions.Permission:
		return l.Text("Accessibility required")
	case extensions.Dependencies:
		return l.Text("Display tools required")
	case extensions.Disabled:
		return l.Text("Extension disabled")
	case extensions.Unavailable:
		return l.Text("Check installation")
	default:
		return l.Text("Not installed")
	}
}

func InstallChoices(screen tcell.Screen, l locale.Language, inventory extensions.Status, selected []string, cursor int) {
	screen.Clear()
	w, h := screen.Size()
	c := panel(screen, l, w, h)
	t := l.Text
	keys := LayoutKeymap([]Shortcut{{"↑/↓", t("Move")}, {"Space", t("Select")}, {"Enter", t("Install")}, {"Esc", t("Cancel")}}, w, min(MaxKeymapRows, max(1, h-4)))
	bottom := h - keys.Rows()
	c.put(0, 0, c.width, "◆ MECA  /  "+t("Extensions"), panelColor(0).Bold(true))
	count := len(inventory.Items)
	row := 1
	if bottom >= count+3 {
		c.put(0, 1, c.width, t("Optional tools"), tcell.StyleDefault)
		row = 3
	}
	step := min(3, max(1, (bottom-row)/max(1, count)))
	first := max(0, cursor-max(1, bottom-row)+1)
	for i, tool := range inventory.Items {
		if i < first || row >= bottom {
			continue
		}
		prefix := "  "
		style := tcell.StyleDefault
		if i == cursor {
			prefix = "› "
			style = panelColor(0).Bold(true)
		}
		box := "[ ] "
		if slices.Contains(selected, tool.ID) {
			box = "[×] "
		}
		label := tool.Label
		if tool.Experimental {
			label += " · " + t("extExperimental")
		}
		c.put(0, row, c.width, prefix+box+label+"   "+ExtensionLabel(l, tool.State), style)
		if step > 1 {
			c.put(6, row+1, c.width-6, t(tool.Description), tcell.StyleDefault.Dim(true))
		}
		row += step
	}
	if row < bottom {
		c.put(0, bottom-1, c.width, t("Install later"), tcell.StyleDefault.Dim(true))
	}
	keys.Draw(screen, bottom)
	screen.HideCursor()
	screen.Show()
}

func VMLabel(l locale.Language, vm vm.Status) string {
	if vm.Phase == "unavailable" || vm.Phase == "broken" {
		return l.Text("Check installation")
	}
	if vm.Override {
		return l.Text("vmOverride")
	}
	if vm.Enabled {
		return l.Text("vmEnabled")
	}
	switch vm.Phase {
	case "ready":
		return l.Text("vmReady")
	case "working":
		return l.Text("vmPreparing")
	}
	return l.Text("vmSetup")
}
