// Purpose: Handle Windows clipboard shortcuts forwarded through the terminal.
// Pattern: Build-selected platform adapter.
// Usage: Copy asynchronously and paste literal text as one editor transaction.
// Related: internal/tui/session/paste.go.
package session

import (
	"github.com/keonho-kim/meca/internal/tui/input"
	"time"

	"context"
	"github.com/gdamore/tcell/v3"
	"github.com/keonho-kim/meca/internal/tui/clipboard"
	"strings"
)

func windowsCopy(ctx context.Context, text string) error { return clipboard.WriteText(ctx, text) }

func windowsPasteKey(e *tcell.EventKey) bool {
	mod := e.Modifiers() & (tcell.ModCtrl | tcell.ModAlt | tcell.ModShift | tcell.ModMeta)
	return e.Key() == tcell.KeyInsert && mod == tcell.ModShift ||
		e.Key() == tcell.KeyCtrlV && (mod == 0 || mod == tcell.ModCtrl || mod == tcell.ModCtrl|tcell.ModShift) ||
		e.Key() == tcell.KeyRune && mod == tcell.ModCtrl|tcell.ModShift && (e.Physical() == tcell.KeyV || strings.EqualFold(e.Str(), "v"))
}

func (a *app) windowsPaste(e *tcell.EventKey) bool {
	if !windowsPasteKey(e) || !localWindows() {
		return false
	}
	a.startTextPaste(clipboard.ReadText)
	return true
}

func (a *app) startTextPaste(read func(context.Context, int) (string, error)) {
	editor, single := a.pasteTarget()
	if editor == nil {
		return
	}
	if a.textPasteBusy || a.imagePasteBusy {
		a.stopNotice = a.language.Text("Paste in progress")
		return
	}
	a.textPasteBusy = true
	result := &textPaste{editor: editor, revision: editor.Revision(), cursor: editor.Cursor, epoch: a.compose.imageEpoch, page: a.page}
	a.workers.Add(1)
	go func() {
		defer a.workers.Done()
		ctx, cancel := context.WithTimeout(a.ctx, 3*time.Second)
		defer cancel()
		text, err := read(ctx, input.MaxBytes)
		if single {
			text = strings.Map(func(r rune) rune {
				if r == '\r' || r == '\n' || r == '\t' {
					return -1
				}
				return r
			}, text)
		} else {
			text = strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\r", "\n")
		}
		result.text, result.err = text, err
		_ = a.post(a.ctx, notice{TextPaste: result})
	}()
}
