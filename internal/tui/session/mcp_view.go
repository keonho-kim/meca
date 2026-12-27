// Purpose: Project MCP menus and exact JSON replies onto the visible terminal rows.
// Pattern: Filtered index and sparse preview window.
// Usage: The settings worker builds previews and the event loop projects visible rows.
// Related: internal/tui/session/mcp.go, internal/tui/session/mcp_form.go, internal/tui/view/preview.go.
package session

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"

	"github.com/keonho-kim/meca/internal/mcp"
	"github.com/keonho-kim/meca/internal/tui/view"
)

// Format small replies without decoding numbers. Keep large or deeply
// nested replies compact and build the sparse line index off the event loop.
func mcpPreview(ctx context.Context, data []byte, width int) (*view.Preview, error) {
	if len(data) <= 16<<10 && bytes.Count(data, []byte("{"))+bytes.Count(data, []byte("[")) <= 128 {
		var buf bytes.Buffer
		if err := json.Indent(&buf, data, "", "  "); err != nil {
			return nil, err
		}
		data = buf.Bytes()
	}
	return view.BuildPreview(ctx, string(data), max(1, width-1), false)
}

func (m *mcpScreen) serverCount() int {
	if m.query == "" {
		return len(m.servers)
	}
	if m.filtered == nil || m.filter != m.query {
		m.filter = m.query
		needle := strings.ToLower(m.query)
		m.filtered = make([]int, 0, len(m.servers))
		for i, s := range m.servers {
			if strings.Contains(strings.ToLower(s.Name), needle) {
				m.filtered = append(m.filtered, i)
			}
		}
	}
	return len(m.filtered)
}

func (m *mcpScreen) serverAt(i int) mcp.Server {
	if m.query != "" {
		i = m.filtered[i]
	}
	return m.servers[i]
}

func (a *app) mcpCount() int {
	switch a.mcp.level {
	case "servers":
		return 1 + a.mcp.serverCount()
	case "registry":
		return len(a.mcp.results)
	case "output":
		return a.mcp.output.Count()
	case "form":
		return len(a.mcp.fields())
	}
	return len(a.mcpRows())
}

func (a *app) renderMCP(w, h int) {
	m := &a.mcp
	t := a.language.Text
	title := "MCP"
	switch m.level {
	case "add":
		title = t("Add MCP server")
	case "servers":
		title = t("MCP servers")
	case "registry":
		title = t("Search registry")
	case "form":
		title += " / " + t("Configuration")
	case "remove":
		title += " / " + t("Remove")
	case "detail", "output":
		title += " / " + m.server.Name
	}
	d := a.menuDisplay(title)
	d.Status = m.message
	if m.level == "form" && !m.editing && m.message == "" {
		d.Note = t("Save only trusted servers. Enabled servers can run tools automatically and receive task data.")
	}
	visible := d.Visible(w, h)
	var rows []view.MenuRow
	switch m.level {
	case "servers", "registry", "output":
		d.Total = a.mcpCount()
	default:
		rows = a.mcpRows()
		d.Total = len(rows)
	}
	d.Selected = min(max(0, d.Total-1), m.rows[m.level])
	if m.rows != nil {
		m.rows[m.level] = d.Selected
	}
	d.Offset = max(0, d.Selected-visible+1)
	end := min(d.Total, d.Offset+visible)
	switch m.level {
	case "output":
		d.Offset = min(d.Selected, max(0, d.Total-visible))
		d.Selected = d.Offset
		m.rows[m.level] = d.Offset
		d.Preview = m.output.Window(d.Offset, visible)
	case "registry", "servers":
		for i := d.Offset; i < end; i++ {
			var row view.MenuRow
			switch {
			case m.level == "registry":
				s := m.results[i]
				row = view.MenuRow{Label: s.Name, Value: s.Target}
			case i == 0:
				row = view.MenuRow{Label: t("Search"), Value: m.query}
			default:
				s := m.serverAt(i - 1)
				row = view.MenuRow{Label: s.Name, Value: s.Scope + " · " + s.Transport, Badge: s.Status}
			}
			d.Rows = append(d.Rows, row)
		}
	default:
		d.Rows = rows[d.Offset:end]
	}
	if d.Total == 0 && d.Status == "" {
		d.Status = t("No matches")
	}
	if m.editing {
		d.Editor = &m.editor
		d.Secret = m.level == "form" && m.fields()[d.Selected] == fieldSecret
		if d.Secret && d.Status == "" {
			d.Status = "-  " + t("Clear credential")
		}
	}
	view.Menu(a.screen, d, w, h)
}
