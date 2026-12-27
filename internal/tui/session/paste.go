// Purpose: Apply bracketed paste as one literal editor transaction without executing pasted commands.
// Pattern: Event-loop input transaction.
// Usage: Terminal paste boundaries select the target; keys accumulate until the closing boundary.
// Related: internal/tui/session/event_loop.go, internal/tui/session/keys.go, internal/tui/input/editor.go.
package session

import (
	"strings"

	"github.com/gdamore/tcell/v3"

	"github.com/keonho-kim/meca/internal/tui/input"
	modelsettings "github.com/keonho-kim/meca/internal/tui/settings/model"
)

type pasteInput struct {
	editor                       *input.Editor
	text                         strings.Builder
	limit                        int
	singleLine, overflow, sawKey bool
}

func (a *app) pasteBoundary(start bool) {
	if start {
		a.clearSelection()
		a.paste = true
		a.pasted = pasteInput{}
		switch {
		case a.configPanel != nil || a.page == "chat" && a.team.hud.BoardFocused():
			return
		case a.question != nil:
			a.pasted.editor, a.pasted.singleLine = &a.question.editor, true
		case a.page == "mcp" && a.mcp.editing:
			a.pasted.editor, a.pasted.singleLine = &a.mcp.editor, true
		case a.page == "chat" || a.page == "files" && a.files.browser.Input && a.files.filePreview == nil && !a.files.fileSendConfirm:
			a.pasted.editor = &a.compose.editor
		case a.page == "model" && a.connection.modelForm != nil && a.connection.modelForm.Editing && !a.connection.modelForm.Confirm:
			a.pasted.editor, a.pasted.singleLine = a.connection.modelForm.Editor(), true
		}
		if a.pasted.editor != nil {
			a.pasted.limit = input.MaxBytes - len(a.pasted.editor.String())
		}
		a.refreshHints()
		return
	}
	if a.paste && a.pasted.editor != nil {
		if a.pasted.overflow {
			a.stopNotice = a.language.Text("Paste cancelled: input is limited to 16 MiB")
		} else if a.pasted.editor != &a.compose.editor || !a.attachTerminalPaste(a.pasted.text.String()) {
			a.pasted.editor.Insert(a.pasted.text.String())
			if a.page == "model" && a.connection.modelForm != nil {
				f := a.connection.modelForm
				if f.Row == modelsettings.Credential {
					f.KeyChanged = true
				}
				f.Invalidate(f.Row != modelsettings.Name)
			}
		}
	}
	a.paste = false
	a.pasted = pasteInput{}
	a.refreshHints()
	a.refreshModelHints()
}

func (a *app) pasteKey(e *tcell.EventKey) {
	if a.pasted.editor == nil {
		return
	}
	a.pasted.sawKey = true
	var text string
	switch e.Key() {
	case tcell.KeyRune:
		text = e.Str()
	case tcell.KeyEnter, tcell.KeyCtrlJ:
		if !a.pasted.singleLine {
			text = "\n"
		}
	case tcell.KeyTab:
		if !a.pasted.singleLine {
			text = "\t"
		}
	}
	if a.pasted.text.Len()+len(text) > a.pasted.limit {
		a.pasted.overflow = true
		return
	}
	a.pasted.text.WriteString(text)
}
