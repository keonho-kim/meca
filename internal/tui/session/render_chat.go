// Purpose: Project viewport and streaming values while reserving composer and candidate rows.
// Pattern: Presentation renderer.
// Usage: Called by render; scrolling uses the same reserved transcript height.
// Related: internal/tui/session/render.go, internal/tui/session/hints.go, internal/tui/view/input.go, internal/tui/viewport/viewport.go.
package session

import (
	"path/filepath"

	"github.com/keonho-kim/meca/internal/agent/work"
	"github.com/keonho-kim/meca/internal/tui/view"
	"github.com/keonho-kim/meca/internal/tui/viewport"
)

func (a *app) chatHeight(width, height int) int {
	return a.chatComposer(width, height).Layout.TranscriptRows
}

func (a *app) chatComposer(width, height int) view.ChatDisplay {
	window := a.composerWindow(width, min(a.opts.Config.UI.InputMaxLines, max(1, height-1)))
	references := a.selectedReferenceLines(width, height-len(window.Rows)-2)
	display := view.ChatDisplay{
		Input: window, References: references, Notice: a.composerNotice(),
		Candidates: view.Completions{
			Language: a.language, Open: a.compose.commandOpen, Busy: a.skills.hintBusy,
			Items: a.compose.commandHints, Selected: a.compose.commandIndex,
		},
	}
	layout := view.Composer(len(window.Rows), height, display.Candidates, display.Notice, len(references))
	if a.team.mode == work.Swarm {
		layout.SwarmRows = a.team.hud.Height(layout.TranscriptRows)
		layout.TranscriptRows -= layout.SwarmRows
	}
	display.Layout = layout
	return display
}

func (a *app) renderChat(width, height int) {
	a.headerTitle = ""
	transcript := a.chatLayout(view.TranscriptWidth(width))
	display := a.chatComposer(width, height)
	window, layout := display.Input, display.Layout
	a.inputRegion = inputRegion{editor: &a.compose.editor, window: window, y: layout.InputY, width: width, revision: a.compose.editor.Revision()}
	available := layout.TranscriptRows
	a.revealPending(transcript, available)
	start := transcript.VisibleStart(available)
	lines := transcript.Window(start, available)
	a.loadToolDetail(transcript)
	if a.scrollbar.x != view.ScrollbarColumn(width) {
		a.scrollbar.dragging = false
	}
	a.scrollbar.x, a.scrollbar.y = view.ScrollbarColumn(width), layout.TranscriptY()
	a.scrollbar.bar = viewport.NewScrollbar(transcript.Count(), available, start)
	if !a.scrollbar.bar.Visible() {
		a.scrollbar.dragging = false
	}
	if a.chat.selectedTranscript != nil && (a.textSelection.Active() || a.textSelection.Dragging()) {
		lines = a.chat.selectedTranscript
	}
	display.Mode = a.team.mode.String()
	if root := a.opts.Session.ProjectRoot; root != "" {
		display.Project = a.opts.Vault.Redact(filepath.Base(root))
	}
	display.Swarm = &a.team.hud
	display.Activity = a.activity()
	display.Usage = a.chat.displayTokens()
	display.Lines = lines
	display.FocusedID = a.chat.chatProjection.focusedID
	display.Scrollbar = a.scrollbar.bar
	view.Chat(a.screen, display, width)
	a.captureChatSources(lines, available, layout.TranscriptY())
}
