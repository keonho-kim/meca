// Purpose: Present editable server fields and explicit discovery operations.
// Pattern: Menu and form transitions.
// Usage: MCP keyboard navigation edits one field at a time.
// Related: internal/tui/session/mcp.go, internal/mcp/config.go.
package session

import (
	"encoding/json"
	"fmt"

	"github.com/keonho-kim/meca/internal/mcp"
	"github.com/keonho-kim/meca/internal/tui/view"
)

var mcpMethods = mcp.InspectorMethods()

func (a *app) mcpRows() []view.MenuRow {
	m := &a.mcp
	t := a.language.Text
	s := m.server
	switch m.level {
	case "root":
		return []view.MenuRow{{Label: t("Add MCP server") + " ›"}, {Label: t("MCP servers") + " ›", Badge: fmt.Sprint(len(m.servers))}}
	case "add":
		return []view.MenuRow{{Label: "STDIO ›"}, {Label: "Streamable HTTP ›"}, {Label: t("Search registry") + " ›"}, {Label: t("Import JSON") + " ›"}}
	case "detail":
		enable := t("Disable")
		if s.Disabled {
			enable = t("Enable")
		}
		rows := []view.MenuRow{{Label: t("Configuration") + " ›", Badge: s.Transport}, {Label: enable}, {Label: t("Remove") + " ›"}}
		if !s.Disabled {
			for _, label := range []string{"Test connection", "Reconnect", "Disconnect"} {
				rows = append(rows, view.MenuRow{Label: t(label)})
			}
			rows = append(rows, view.MenuRow{Label: t("Parameters") + " JSON", Value: m.params})
			for _, method := range mcpMethods {
				rows = append(rows, view.MenuRow{Label: method})
			}
		}
		return rows
	case "remove":
		return []view.MenuRow{{Label: t("Back")}, {Label: t("Remove") + " " + s.Name}}
	case "form":
		return a.mcpFormRows()
	}
	return nil
}

func (m *mcpScreen) form(s mcp.Server) {
	m.level = "form"
	m.server = s
	m.secret = ""
	m.args = "[]"
	if len(s.Args) > 0 {
		b, _ := json.Marshal(s.Args)
		m.args = string(b)
	}
	m.rows["form"] = 0
}

func (m *mcpScreen) edit(v string) { m.editor.Set(v); m.editing = true }
func (a *app) selectMCP(i int) {
	m := &a.mcp
	switch m.level {
	case "root":
		if i == 0 {
			m.level = "add"
		} else {
			m.level = "servers"
			a.mcpRun("list")
		}
	case "add":
		m.query = ""
		if i >= 2 {
			m.edit("")
			return
		}
		transport := "stdio"
		if i == 1 {
			transport = "http"
		}
		m.form(mcp.Server{Scope: "project", Transport: transport})
	case "registry":
		if i < len(m.results) {
			m.form(m.results[i])
		}
	case "servers":
		if i == 0 {
			m.edit(m.query)
			return
		}
		m.server = m.serverAt(i - 1)
		m.level = "detail"
		m.params = "{}"
		m.rows["detail"] = 0
	case "detail":
		switch i {
		case 0:
			m.form(m.server)
		case 1:
			m.server.Disabled = !m.server.Disabled
			a.mcpRun("save")
		case 2:
			m.level = "remove"
			m.rows["remove"] = 0
		case 3:
			a.mcpRun("connect")
		case 4:
			a.mcpRun("reconnect")
		case 5:
			a.mcpRun("disconnect")
		case 6:
			m.edit(m.params)
		default:
			a.mcpRun(mcpMethods[i-7])
		}
	case "remove":
		if i == 0 {
			m.level = "detail"
		} else {
			a.mcpRun("remove")
		}
	case "form":
		s := &m.server
		if i < 2 && s.Revision != "" {
			return
		}
		switch m.fields()[i] {
		case fieldName:
			m.edit(s.Name)
		case fieldScope:
			if s.Scope == "project" {
				s.Scope = "global"
			} else {
				s.Scope = "project"
			}
		case fieldTarget:
			m.edit(s.Target)
		case fieldArgs:
			m.edit(m.args)
		case fieldEnv:
			m.edit(s.Env)
		case fieldSecret:
			m.edit("")
		case fieldSampling:
			s.Sampling = !s.Sampling
		case fieldRoots:
			s.Roots = !s.Roots
		case fieldSave:
			var args []string
			if json.Unmarshal([]byte(m.args), &args) != nil {
				m.message = "Invalid JSON array"
				return
			}
			s.Args = args
			a.mcpRun("save")
		}
	}
}

func (m *mcpScreen) commit() bool {
	text := m.editor.String()
	switch m.level {
	case "servers":
		m.query = text
	case "add":
		if m.rows["add"] == 2 {
			m.query = text
			return true
		}
		var s mcp.Server
		if json.Unmarshal([]byte(text), &s) != nil {
			m.message = "Invalid server JSON"
			return false
		}
		s.Revision = ""
		s.Roots, s.Sampling = false, false
		s.HasSecret = false
		if s.Scope == "" {
			s.Scope = "project"
		}
		m.form(s)
	case "detail":
		if !json.Valid([]byte(text)) {
			m.message = "Invalid JSON"
			return false
		}
		m.params = text
	case "form":
		switch m.fields()[m.rows["form"]] {
		case fieldName:
			m.server.Name = text
		case fieldTarget:
			m.server.Target = text
		case fieldArgs:
			m.args = text
		case fieldEnv:
			m.server.Env = text
		case fieldSecret:
			m.secret = text
		}
	}
	return true
}
