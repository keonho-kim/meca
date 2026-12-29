// Purpose: Apply bracketed paste as one literal editor transaction without executing pasted commands.
// Pattern: Event-loop input transaction.
// Usage: Terminal paste boundaries select the target; keys accumulate until the closing boundary.
// Related: internal/tui/session/event_loop.go, internal/tui/session/keys.go, internal/tui/input/editor.go.
package session

import (
	"errors"
	"io"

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

func (a *app) pasteTarget() (*input.Editor, bool) {
	switch {
	case a.configPanel != nil || a.page == "chat" && a.team.hud.BoardFocused():
		return nil, false
	case a.question != nil:
		return &a.question.editor, true
	case a.page == "mcp" && a.mcp.editing:
		return &a.mcp.editor, true
	case a.page == "chat" || a.page == "files" && a.files.browser.Input && a.files.filePreview == nil && !a.files.fileSendConfirm:
		return &a.compose.editor, false
	case a.page == "model" && a.connection.modelForm != nil && a.connection.modelForm.Editing && !a.connection.modelForm.Confirm:
		return a.connection.modelForm.Editor(), true
	default:
		return nil, false
	}
}

func (a *app) pasteBoundary(start bool) {
	if start {
		a.clearSelection()
		a.paste = true
		a.pasted = pasteInput{}
		a.pasted.editor, a.pasted.singleLine = a.pasteTarget()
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

// A completed desktop read belongs to the exact draft that requested it.
type textPaste struct {
	editor          *input.Editor
	revision, epoch uint64
	cursor          int
	page, text      string
	err             error
}

func (a *app) receiveTextPaste(n *textPaste) {
	a.textPasteBusy = false
	editor, _ := a.pasteTarget()
	if a.paste || editor == nil || editor != n.editor || a.page != n.page || a.compose.imageEpoch != n.epoch || editor.Revision() != n.revision || editor.Cursor != n.cursor {
		a.stopNotice = a.language.Text("Input changed. Paste again.")
		return
	}
	switch {
	case errors.Is(n.err, io.EOF) && editor == &a.compose.editor:
		a.pasteImage(false)
		return
	case n.err != nil && !errors.Is(n.err, io.ErrShortBuffer):
		a.stopNotice = a.language.Text("Clipboard unavailable. Try pasting again.")
		return
	}
	a.pasteBoundary(true)
	a.pasted.sawKey = true
	if n.err != nil || len(n.text) > a.pasted.limit {
		a.pasted.overflow = true
	} else {
		a.pasted.text.WriteString(n.text)
	}
	a.pasteBoundary(false)
}
