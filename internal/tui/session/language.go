// Purpose: Stage and confirm the terminal language preference before persisting and applying it.
// Pattern: Event-loop settings presentation with owned background persistence.
// Usage: !language opens settings; arrow keys select and y confirms saving after Enter.
// Related: internal/tui/session/language_save.go, internal/tui/session/render_language.go.
package session

import (
	"strings"

	"github.com/gdamore/tcell/v3"

	"github.com/keonho-kim/meca/internal/commands"
	"github.com/keonho-kim/meca/internal/tui/input"
	"github.com/keonho-kim/meca/internal/tui/locale"
	"github.com/keonho-kim/meca/internal/tui/view"
)

var languageChoices = locale.Choices()

func (a *app) openLanguage() {
	a.files.cancelDirectory()
	a.stopNotice, a.status = "", ""
	a.page, a.choice = "language", 0
	a.languageConfirm = false
	for i, choice := range languageChoices {
		if choice.Value == a.opts.Config.Language {
			a.choice = i
			break
		}
	}
	a.menuInput.Set("")
}

func (a *app) languageKey(e *tcell.EventKey) {
	if a.languageConfirm {
		switch confirmationKey(e) {
		case confirmEdit:
			a.languageConfirm = false
		case confirmAccept:
			a.languageConfirm = false
			a.saveLanguage()
		case confirmReject:
			a.languageConfirm = false
			a.page, a.status = "chat", ""
		}
		return
	}
	if a.menuInput.String() != "" || e.Key() == tcell.KeyRune && (strings.HasPrefix(e.Str(), ":") || strings.HasPrefix(e.Str(), "!")) {
		switch e.Key() {
		case tcell.KeyEscape:
			a.menuInput.Set("")
		case tcell.KeyEnter:
			if a.menuInput.String() == ":q" {
				a.page = "chat"
				a.menuInput.Set("")
			}
		default:
			input.EditKey(&a.menuInput, e)
		}
		return
	}
	switch e.Key() {
	case tcell.KeyRight, tcell.KeyLeft, tcell.KeyUp, tcell.KeyDown:
		delta := 1
		if e.Key() == tcell.KeyLeft || e.Key() == tcell.KeyUp {
			delta = -1
		}
		a.choice = (a.choice + delta + len(languageChoices)) % len(languageChoices)
	case tcell.KeyEnter:
		a.languageConfirm = true
	case tcell.KeyEscape:
		a.page, a.status = "chat", ""
	}
}

func (a *app) languageShortcuts() []view.Shortcut {
	if a.languageConfirm {
		return settingsConfirmationShortcuts()
	}
	keys := []view.Shortcut{{Key: "Ctrl+C", Label: "Exit"}}
	if a.menuInput.String() != "" {
		if command, err := commands.Parse(a.menuInput.String()); err == nil && (command.Kind == commands.Quit || command.Kind == commands.Exit || command.Kind == commands.NewSession) {
			keys = append(keys, view.Shortcut{Key: "Enter", Label: a.commandEnterLabel(command.Kind)})
		}
		return append(keys, view.Shortcut{Key: "Esc", Label: "Cancel"}, view.Shortcut{Key: "Ctrl+U", Label: "Clear field"})
	}
	return append(keys, view.Shortcut{Key: "→", Label: "Next value"}, view.Shortcut{Key: "↑/↓", Label: "Select"}, view.Shortcut{Key: "←", Label: "Previous value"}, view.Shortcut{Key: "Enter", Label: "Review save"}, view.Shortcut{Key: "Esc", Label: "Close"})
}
