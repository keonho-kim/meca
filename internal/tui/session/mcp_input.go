// Purpose: Route server-requested information to an isolated editor outside the chat draft.
// Pattern: Transient input overlay on the terminal event loop.
// Usage: MCP changes post a wake-up, then the UI reads only pending questions.
// Related: internal/mcp/interaction.go, internal/tui/session/events.go.
package session

import (
	"encoding/json"

	"github.com/gdamore/tcell/v3"

	"github.com/keonho-kim/meca/internal/mcp"
	"github.com/keonho-kim/meca/internal/tui/input"
	"github.com/keonho-kim/meca/internal/tui/view"
)

type mcpPrompt struct {
	ID, Server, Kind, Session string
	Payload                   json.RawMessage
	editor                    input.Editor
	errorText                 string
	scroll, width, page       int
	preview                   *view.Preview
}

func (a *app) refreshMCPInput() {
	raw, err := a.opts.MCP.Run(a.ctx, mcp.Request{Action: "pending"})
	var items []mcpPrompt
	if err != nil || json.Unmarshal(raw, &items) != nil || len(items) == 0 {
		a.question = nil
		return
	}
	for i := range items {
		if a.question != nil && items[i].ID == a.question.ID {
			return
		}
	}
	a.question = &items[0]
}

func (a *app) inputMCPKey(e *tcell.EventKey) {
	q := a.question
	switch e.Key() {
	case tcell.KeyPgUp:
		q.scroll = max(0, q.scroll-max(1, q.page))
		return
	case tcell.KeyPgDn:
		q.scroll += max(1, q.page)
		return
	case tcell.KeyEscape, tcell.KeyEnter:
	default:
		input.EditKey(&q.editor, e)
		return
	}
	action := "accept"
	var content any
	if e.Key() == tcell.KeyEscape {
		action = "cancel"
	} else if q.Kind == "oauth" {
		content = q.editor.String()
	} else if q.editor.String() != "" {
		if json.Unmarshal([]byte(q.editor.String()), &content) != nil {
			q.errorText = "Invalid JSON"
			return
		}
	} else {
		content = map[string]any{}
	}
	body, _ := json.Marshal(map[string]any{"id": q.ID, "action": action, "content": content})
	_, err := a.opts.MCP.Run(a.ctx, mcp.Request{Action: "respond", Params: body})
	if err != nil {
		q.errorText = "Invalid response"
	}
	a.refreshMCPInput()
}

func (a *app) renderMCPInput(w, h int) {
	q := a.question
	if q.preview == nil || q.width != w {
		preview, err := view.BuildPreview(a.ctx, string(q.Payload), w, false)
		if err != nil {
			return
		}
		q.preview, q.width = preview, w
	}
	t := a.language.Text
	keymap := view.LayoutKeymap([]view.Shortcut{{Key: "Enter", Label: t("Apply")}, {Key: "Esc", Label: t("Cancel")}, {Key: "PgUp/PgDn", Label: t("Page")}, {Key: "Ctrl+U", Label: t("Clear field")}}, w, min(2, h-3))
	y := h - keymap.Rows() - 1
	q.page = max(1, y-1)
	if q.errorText != "" && q.page > 1 {
		q.page--
		view.Text(a.screen, 0, y-1, w, q.errorText, tcell.StyleDefault.Bold(true))
	}
	q.scroll = min(q.scroll, max(0, q.preview.Count()-q.page))
	view.Text(a.screen, 0, 0, w, "◆ MCP  /  "+q.Server+"  ·  "+q.Kind+"  "+q.Session, view.SelectionStyle(true))
	for i, line := range q.preview.Window(q.scroll, q.page) {
		view.Text(a.screen, 0, 1+i, w, line.Text, tcell.StyleDefault)
	}
	view.MenuInput(a.screen, &q.editor, q.Kind == "oauth", 0, y, w)
	keymap.Draw(a.screen, y+1)
}
