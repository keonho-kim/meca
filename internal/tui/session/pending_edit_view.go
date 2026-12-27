// Purpose: Project queued-message editing status and executable keyboard hints.
// Pattern: Presentation projection.
// Usage: Chat layout reserves the notice row; footer selection uses queued-editor hints.
// Related: internal/tui/session/render_chat.go, internal/tui/session/keymap.go, internal/tui/session/pending_edit.go.
package session

import (
	"fmt"
	"strings"

	"github.com/keonho-kim/meca/internal/tui/view"
)

func (a *app) composerNotice() string {
	if a.compose.queued.Edit == nil {
		if n := len(a.compose.steeringDrafts); n > 0 && a.stopNotice == "" {
			message := a.compose.steeringDrafts[n-1].Text
			preview, _ := a.opts.Vault.RedactRange(message, 0, min(len(message), 640))
			return fmt.Sprintf("↗ %s · %d  %s", a.language.Text("Pending direction"), n, strings.Join(strings.Fields(preview), " "))
		}
		if a.compose.queued.Paused {
			return a.language.Text("Recovered requests paused; edit the queue or press Enter with an empty draft to resume")
		}
		return a.stopNotice
	}
	text := a.language.Format("Editing queued request %d / %d", a.compose.queued.Edit.Index+1, len(a.compose.queued.Messages))
	if a.stopNotice != "" {
		text += " · " + a.stopNotice
	}
	return text
}

func (a *app) pendingEditShortcuts() []view.Shortcut {
	keys := []view.Shortcut{
		{Key: "Ctrl+C", Label: "Exit"},
		{Key: "Esc", Label: "Cancel edit"},
		{Key: "Ctrl+Backspace", Label: "Cancel reservation"},
		{Key: "Enter", Label: "Save edit"}, {Key: "Tab", Label: "Save edit"},
		{Key: "Shift+Enter", Label: "Newline"},
		{Key: "PgUp/PgDn", Label: "Scroll"},
	}
	if !a.pendingEditChanged() {
		keys = append(keys, view.Shortcut{Key: "Shift+↑/↓/←/→", Label: "Browse queue"})
	}
	keys = a.appendImageShortcuts(keys)
	if a.canToggleThinking() {
		keys = append(keys, a.thinkingShortcut())
	}
	if a.hasToolDetails() {
		label := "Fold tools"
		if a.chat.output.Collapsed {
			label = "Expand tools"
		}
		keys = append(keys, view.Shortcut{Key: "Ctrl+O", Label: label})
	}
	return keys
}
