// Purpose: Edit the interface language inside the session information panel.
// Pattern: Panel-local draft with explicit commit and cancellation.
// Usage: Tab expands the native names. Enter saves, Esc discards the draft.
// Related: internal/tui/session/config_view.go, internal/tui/session/language_save.go.
package session

import (
	"github.com/gdamore/tcell/v3"

	"github.com/keonho-kim/meca/internal/config"
	"github.com/keonho-kim/meca/internal/tui/locale"
)

var languageChoices = locale.Choices()

func languageIndex(value config.Language) int {
	for i, choice := range languageChoices {
		if choice.Value == value {
			return i
		}
	}
	return 0
}

func (a *app) languageKey(key tcell.Key) {
	panel := a.configPanel
	info := panel.details
	panel.message = ""
	switch key {
	case tcell.KeyEscape, tcell.KeyLeft, tcell.KeyBacktab, tcell.KeyTab:
		info.language = -1
	case tcell.KeyUp:
		info.language = (info.language + len(languageChoices) - 1) % len(languageChoices)
	case tcell.KeyDown:
		info.language = (info.language + 1) % len(languageChoices)
	case tcell.KeyHome:
		info.language = 0
	case tcell.KeyEnd:
		info.language = len(languageChoices) - 1
	case tcell.KeyEnter:
		value := languageChoices[info.language].Value
		if value == a.opts.Config.Language {
			info.language = -1
			return
		}
		if a.work.state.active() {
			panel.message = a.language.Text("Stop the current task before changing settings")
			return
		}
		panel.saving = true
		panel.message = a.language.Text("Saving settings")
		a.saveLanguage(value)
	}
}
