// Purpose: Verify MCP settings replacement and lossless inspection in the terminal.
// Pattern: Terminal event lifecycle scenario.
// Usage: go test ./internal/tui/session -run TestMCP.
// Related: internal/tui/session/mcp.go, internal/mcp/config.go.
package session

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/gdamore/tcell/v3"

	"github.com/keonho-kim/meca/internal/mcp"
)

func TestMCPRefreshAndInspect(t *testing.T) {
	a := &app{mcp: mcpScreen{rows: map[string]int{}}}
	s := mcp.Server{Name: "one", Scope: "project", Transport: "stdio", Target: "fixture", Args: []string{"old"}, Disabled: true, Roots: true, Sampling: true, HasSecret: true}
	a.mcp.servers = []mcp.Server{s}
	next := mcp.Server{Name: "one", Scope: "project", Transport: "stdio", Target: "fixture", Revision: "new"}
	data, err := json.Marshal([]mcp.Server{next})
	if err != nil {
		t.Fatal(err)
	}
	a.mcp.job = &mcpNotice{action: "save", data: data}
	a.receiveMCP(a.mcp.job)
	a.selectMCP(1)
	if got := a.mcp.server; got.Revision != "new" || got.Disabled || got.Sampling || got.HasSecret || got.Roots || len(got.Args) > 0 {
		t.Fatal("previous registration survived refresh", got)
	}
	output, err := mcpPreview(t.Context(), []byte(`{"id":9007199254740993}`), 80)
	if err != nil {
		t.Fatal(err)
	}
	a.mcp.job = &mcpNotice{action: "tools/call", output: output}
	a.receiveMCP(a.mcp.job)
	rows := a.mcp.output.Window(0, 24)
	var reply strings.Builder
	for _, row := range rows {
		reply.WriteString(row.Text)
	}
	if !strings.Contains(reply.String(), "9007199254740993") {
		t.Fatalf("reply changed: %q", rows)
	}
}

func TestMCPFormMasksSecretsInBothTransports(t *testing.T) {
	for _, transport := range []string{"http", "stdio"} {
		a := screenFixture(t)
		a.page = "mcp"
		a.mcp.rows = make(map[string]int)
		a.mcp.form(mcp.Server{Transport: transport, Scope: "project"})
		// Reach the credential through visible fields. HTTP has no process arguments.
		next := 3
		if transport == "stdio" {
			next += 2
		}
		for range next {
			a.mcpKey(tcell.NewEventKey(tcell.KeyDown, "", 0))
		}
		a.mcpKey(tcell.NewEventKey(tcell.KeyEnter, "", 0))
		if !a.mcp.editing {
			t.Fatal("secret field could not be opened", transport)
		}
		const secret = "sample-private-token"
		typeInput(a, secret)
		for _, width := range []int{26, 96} {
			a.screen.SetSize(width, 14)
			a.render()
			frame := strings.Join(screenRows(a, 14), " ")
			if strings.Contains(frame, "sample") || !strings.Contains(frame, "•") {
				t.Fatal("credential not masked", transport, width)
			}
		}
		a.mcpKey(tcell.NewEventKey(tcell.KeyEnter, "", 0))
		if a.mcp.secret != secret || a.mcp.server.Env != "" {
			t.Fatal("edited wrong field", transport)
		}
	}
}
