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

	"github.com/keonho-kim/meca/internal/commands/extensions"
	"github.com/keonho-kim/meca/internal/mcp"
	"github.com/keonho-kim/meca/internal/tui/view"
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

func mcpFixture(t *testing.T) *app {
	t.Helper()
	a := screenFixture(t)
	a.opts.MCP = mcp.New(a.opts.State, a.opts.Session.ProjectRoot, a.opts.Vault)
	t.Cleanup(func() {
		if err := a.opts.MCP.Close(); err != nil {
			t.Error(err)
		}
	})
	return a
}

func TestMCPProjectRegistrationLifecycle(t *testing.T) {
	a := mcpFixture(t)
	wait := func() {
		t.Helper()
		for a.mcp.job != nil {
			select {
			case n := <-a.events:
				a.receive(n)
			case <-t.Context().Done():
				t.Fatal("MCP action did not finish")
			}
		}
		a.render()
		if a.mcp.message != "" {
			t.Fatal(a.mcp.message)
		}
	}
	a.openMCP()
	wait()
	key := a.press
	key(tcell.KeyEnter, tcell.KeyEnd, tcell.KeyEnter)
	typeInput(a, `{"name":"docs","transport":"stdio","target":"tool","args":["one","two"],"revision":"old","roots":true,"sampling":true,"hasSecret":true}`)
	key(tcell.KeyEnter)
	a.render()
	server := a.mcp.server
	if a.mcp.level != "form" || server.Revision != "" || server.Roots || server.Sampling || server.HasSecret || server.Scope != "project" {
		t.Fatal("import retained authority")
	}
	key(tcell.KeyEnd, tcell.KeyEnter)
	wait()
	saved, err := a.opts.MCP.Resolve("docs")
	if err != nil || saved.Revision == "" || len(a.mcp.servers) != 1 || len(a.mcp.servers[0].Args) != 2 || a.mcp.servers[0].Roots || a.mcp.servers[0].Sampling {
		t.Fatal("registration lost arguments or gained permissions", err)
	}
	key(tcell.KeyHome, tcell.KeyEnter)
	typeInput(a, "DOC")
	key(tcell.KeyEnter, tcell.KeyEnd, tcell.KeyEnter)
	a.render()
	if a.mcp.level != "detail" || a.mcp.server.Name != "docs" {
		t.Fatal("cannot select filtered server")
	}
	// Imported privileges remain off until explicitly enabled in settings.
	key(tcell.KeyEnter)
	edit := func(field mcpField, value string) {
		t.Helper()
		key(tcell.KeyHome)
		for _, f := range a.mcp.fields() {
			if f == field {
				key(tcell.KeyEnter)
				if value != "" {
					key(tcell.KeyCtrlU)
					typeInput(a, value)
					key(tcell.KeyEnter)
				}
				return
			}
			key(tcell.KeyDown)
		}
		t.Fatal("field unavailable")
	}
	edit(fieldTarget, "local-docs")
	edit(fieldArgs, `["--offline"]`)
	edit(fieldEnv, "DOCS_KEY")
	edit(fieldRoots, "")
	edit(fieldSave, "")
	wait()
	updated := a.mcp.servers[0]
	if !updated.Roots || updated.Sampling || updated.Target != "local-docs" || len(updated.Args) != 1 || updated.Env != "DOCS_KEY" || updated.Revision == saved.Revision {
		t.Fatal("saved configuration lost an edit or changed another capability")
	}
	key(tcell.KeyEnd, tcell.KeyEnter, tcell.KeyDown, tcell.KeyEnter)
	wait()
	if _, err := a.opts.MCP.Resolve("docs"); err == nil {
		t.Fatal("disabled server remained available")
	}
	key(tcell.KeyEnd, tcell.KeyEnter, tcell.KeyDown, tcell.KeyDown, tcell.KeyEnter)
	a.render()
	if a.mcp.level != "remove" {
		t.Fatal("removal skipped confirmation")
	}
	key(tcell.KeyDown, tcell.KeyEnter)
	wait()
	if len(a.mcp.servers) != 0 {
		t.Fatal("removed server still listed")
	}
	key(tcell.KeyEscape, tcell.KeyEscape)
	if a.page != "chat" {
		t.Fatal("did not return to composer")
	}
}

func TestMCPInputKeepsDraftAndMasksCallback(t *testing.T) {
	a := mcpFixture(t)
	typeInput(a, "keep draft")
	a.question = &mcpPrompt{Server: "docs", Kind: "oauth", Payload: json.RawMessage(`{"url":"https://example.org/authorize"}`)}
	typeInput(a, "sensitive-code")
	a.render()
	if strings.Contains(strings.Join(screenRows(a, 24), ""), "sensitive-code") {
		t.Fatal("callback visible on screen")
	}
	a.press(tcell.KeyEscape)
	if a.question != nil || a.compose.editor.String() != "keep draft" {
		t.Fatal("callback changed draft")
	}
	a.question = &mcpPrompt{Server: "docs", Kind: "elicitation", Payload: json.RawMessage(`{"message":"Choose"}`)}
	typeInput(a, "{")
	a.press(tcell.KeyEnter, tcell.KeyPgDn, tcell.KeyPgUp)
	a.render()
	if a.question == nil || a.question.errorText == "" {
		t.Fatal("invalid response discarded")
	}
	a.press(tcell.KeyCtrlU)
	typeInput(a, "{}")
	a.press(tcell.KeyEnter)
	if a.question != nil || a.compose.editor.String() != "keep draft" {
		t.Fatal("closed prompt changed draft")
	}
}

func TestExtensionChoicesShowSelectedTools(t *testing.T) {
	a := screenFixture(t)
	status := extensions.Inventory(a.opts.State)
	for _, width := range []int{42, 100} {
		a.screen.SetSize(width, 16)
		render := func(chosen []string) string {
			view.InstallChoices(a.screen, a.language, status, chosen, 0)
			return strings.Join(screenRows(a, 16), " ")
		}
		initial := render(nil)
		selected := render([]string{extensions.Browser})
		if initial == selected || !strings.Contains(selected, "Browser") {
			t.Fatalf("selected extension is not visible at width %d", width)
		}
	}
}
