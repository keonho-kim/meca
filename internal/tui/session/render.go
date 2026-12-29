// Purpose: Coordinate session screens and bounded output projections from event-loop state.
// Pattern: Presentation renderer.
// Usage: Called by the terminal event loop after input or worker events.
// Related: internal/tui/session/app.go, internal/tui/viewport/viewport.go, internal/tui/session/render_files.go, internal/tui/session/render_chat.go, internal/tui/session/keymap.go, internal/tui/session/render_menu.go.
package session

import (
	"time"

	"github.com/gdamore/tcell/v3"

	"github.com/keonho-kim/meca/internal/diagnostics"
	"github.com/keonho-kim/meca/internal/tui/textlayout"
	"github.com/keonho-kim/meca/internal/tui/view"
)

func (a *app) render() {
	a.chat.sampleUsage()
	page := a.focus().page()
	w, h := a.screen.Size()
	if page != "chat" || w < 12 || h < 4 {
		a.cancelToolDetail()
		a.releaseOriginalDocument()
		a.chat.chatVisible = nil
		if a.chat.chatProjection.layout.Count() > 0 {
			a.chat.output.ReleaseDisplay()
		}
		a.chat.chatProjection = chatProjection{}
	}
	if page == "model" && a.connection.modelForm == nil {
		a.initializeModelForm()
	}
	if a.selectionPage != a.page || a.question != nil {
		a.clearSelection()
	}
	a.inputRegion = inputRegion{}
	if a.selectionSources == nil {
		a.selectionSources = make(map[int]textlayout.Fragment)
	} else {
		clear(a.selectionSources)
	}
	a.screen.Clear()
	a.screen.HideCursor()
	if page != "chat" || w < 12 || h < 4 {
		a.scrollbar = scrollbarState{}
	}
	if w < 12 || h < 4 {
		a.footerRows = 0
		a.clearSelection()
		view.Text(a.screen, 0, 0, w, a.language.Text("Resize terminal"), tcell.StyleDefault)
		a.screen.Show()
		return
	}
	if a.question != nil {
		a.renderMCPInput(w, h)
		a.screen.Show()
		return
	}
	if a.configPanel != nil {
		// Keep three body rows and a keyboard hint even at 12×4.
		if h == 4 {
			a.renderConfig(w, 3)
			a.textSelection.Draw(a.screen)
			view.LayoutKeymap(a.shortcuts(), w, 1).Draw(a.screen, 3)
			a.footerRows = 1
		} else {
			footer := view.LayoutFooter(a.shortcuts(), w, h-1)
			a.footerRows = footer.Rows()
			a.renderConfig(w, h-a.footerRows)
			a.textSelection.Draw(a.screen)
			footer.Draw(a.screen, a.footerStatus(), h-a.footerRows)
		}
		a.screen.Show()
		return
	}
	body, footer := a.footerLayout(w, h)
	a.footerRows = h - body
	switch page {
	case "files":
		a.renderFiles(w, body)
	case "chat":
		a.renderChat(w, body)
	case "model":
		a.renderModel(w, body)
	default:
		a.renderMenu(w, body)
	}
	a.captureInputSources()
	a.reanchorInputSelection(body)
	a.textSelection.Draw(a.screen)
	a.drawCompaction(w)
	footer.Draw(a.screen, a.footerStatus(), h-footer.Rows())
	a.screen.Show()
	if page == "chat" && a.requestClock != nil {
		if a.inputPaint {
			diagnostics.Phase(a.requestClock, "input_paint", a.sentAt)
			a.inputPaint = false
		}
		if a.outputPaint {
			diagnostics.Phase(a.requestClock, "output_paint", a.sentAt)
			a.outputPaint = false
			a.sentAt = time.Time{}
			a.requestClock = nil
		}
	}
}

func (a *app) footerStatus() view.Status {
	status := view.Status{Language: a.language, Value: a.footerModel()}
	switch {
	case a.textSelection.Active() && a.clipboard.feedback != "":
		status.Notice = a.clipboard.feedback
	case a.configPanel != nil && a.configPanel.details != nil && a.opts.Session.DisplayRoot != "":
		status.Label = "Project"
		status.Value = a.opts.Vault.Redact(a.opts.Session.DisplayRoot)
	case a.page == "model":
		status.Label = "Current session"
	}
	return status
}
