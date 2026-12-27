// Purpose: Manage hierarchical MCP settings navigation and cancellable server requests.
// Pattern: Terminal event-loop state.
// Usage: !mcp opens the two-entry root menu.
// Related: internal/tui/session/mcp_form.go, internal/tui/session/events.go, internal/mcp/runtime.go.
package session

import (
	"context"
	"encoding/json"

	"github.com/gdamore/tcell/v3"
	"github.com/keonho-kim/meca/internal/mcp"
	"github.com/keonho-kim/meca/internal/tui/input"
	"github.com/keonho-kim/meca/internal/tui/view"
)

type mcpScreen struct {
	level                                string
	rows                                 map[string]int
	servers, results                     []mcp.Server
	server                               mcp.Server
	query, secret, args, params, message string
	editing                              bool
	editor                               input.Editor
	output                               *view.Preview
	filtered                             []int
	filter                               string
	cancel                               context.CancelFunc
	job                                  *mcpNotice
}

type mcpNotice struct {
	action string
	data   json.RawMessage
	output *view.Preview
	err    error
}

func (a *app) openMCP() {
	a.page = "mcp"
	a.menuInput.Set("")
	a.mcp = mcpScreen{level: "root", rows: map[string]int{}}
	a.mcpRun("list")
}

func (a *app) mcpRun(action string) {
	m := &a.mcp
	if m.cancel != nil {
		return
	}
	q := mcp.Request{Action: action, Server: m.server, Params: json.RawMessage(m.params)}
	if action == "registry" {
		q.Params, _ = json.Marshal(map[string]string{"search": m.query})
	}
	if action == "save" {
		q.Secret = m.secret
		q.ClearSecret = m.secret == "-"
		if q.ClearSecret {
			q.Secret = ""
		}
	}
	ctx, cancel := context.WithCancel(a.ctx)
	job := &mcpNotice{action: action}
	m.cancel, m.job, m.message = cancel, job, "…"
	runtime := a.opts.MCP
	width, _ := a.screen.Size()
	a.workers.Add(1)
	go func() {
		defer a.workers.Done()
		defer cancel()
		job.data, job.err = runtime.Run(ctx, q)
		if job.err == nil {
			switch action {
			case "list", "save", "remove", "disconnect", "registry":
			default:
				job.output, job.err = mcpPreview(ctx, job.data, width)
				job.data = nil
			}
		}
		_ = a.post(a.ctx, notice{MCP: job})
	}()
}

func (a *app) receiveMCP(n *mcpNotice) {
	m := &a.mcp
	if m.job != n {
		return
	}
	m.cancel, m.job, m.message = nil, nil, ""
	if n.err != nil {
		m.message = n.err.Error()
		return
	}
	switch n.action {
	case "list", "save", "remove", "disconnect":
		var servers []mcp.Server
		if json.Unmarshal(n.data, &servers) != nil {
			return
		}
		m.servers = servers
		m.filtered = nil
		if n.action != "list" {
			m.level = "servers"
			m.secret = ""
		}
	case "registry":
		var results []mcp.Server
		if json.Unmarshal(n.data, &results) == nil {
			m.results = results
			m.level = "registry"
			m.rows[m.level] = 0
		}
	default:
		m.output = n.output
		m.level = "output"
		m.rows["output"] = 0
	}
}

func (a *app) mcpKey(e *tcell.EventKey) {
	m := &a.mcp
	if m.cancel != nil {
		if e.Key() == tcell.KeyEscape {
			m.cancel()
		}
		return
	}
	if m.editing {
		switch e.Key() {
		case tcell.KeyEscape:
			m.editing = false
			m.editor = input.Editor{}
		case tcell.KeyEnter:
			if m.commit() {
				if m.level == "add" && m.rows["add"] == 2 {
					a.mcpRun("registry")
				}
				m.editing = false
				m.editor = input.Editor{}
			}
		default:
			input.EditKey(&m.editor, e)
		}
		return
	}
	m.message = ""
	last := max(0, a.mcpCount()-1)
	i := min(last, m.rows[m.level])
	switch e.Key() {
	case tcell.KeyUp:
		i = max(0, i-1)
	case tcell.KeyDown:
		i = min(last, i+1)
	case tcell.KeyPgUp:
		i = max(0, i-a.menuPageSize())
	case tcell.KeyPgDn:
		i = min(last, i+a.menuPageSize())
	case tcell.KeyHome:
		i = 0
	case tcell.KeyEnd:
		i = last
	case tcell.KeyLeft, tcell.KeyEscape:
		switch m.level {
		case "root":
			a.page = "chat"
			a.mcp = mcpScreen{}
		case "detail":
			m.level = "servers"
			a.mcpRun("list")
		case "form":
			m.secret = ""
			if m.server.Revision != "" {
				m.level = "servers"
			} else {
				m.level = "add"
			}
		case "registry":
			m.level = "add"
		case "output", "remove":
			m.output = nil
			m.level = "detail"
		default:
			m.level = "root"
		}
		return
	case tcell.KeyRight, tcell.KeyEnter:
		a.selectMCP(i)
		return
	}
	m.rows[m.level] = i
}
