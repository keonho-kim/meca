// Purpose: Verify browser tools obey scope, observed-page, credential and lazy-install boundaries.
// Pattern: Native preparation contract tests without browser downloads.
// Usage: go test ./internal/tools/local -run TestBrowser.
// Related: internal/tools/local/browser.go, internal/tools/local/catalog/browser.go.
package local

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"

	toolapi "github.com/keonho-kim/meca/internal/agent/tool"
	"github.com/keonho-kim/meca/internal/policy"
)

func TestBrowserToolsOmittedWithoutInstallation(t *testing.T) {
	e, _ := testExecutor(t)
	var commands bool
	for _, definition := range e.Definitions() {
		switch definition.Name {
		case toolapi.BrowserAction, toolapi.BrowserInspect:
			t.Errorf("browser is uninstalled, yet %s was advertised", definition.Name)
		case "execute_command":
			commands = true
		}
	}
	if !commands {
		t.Fatal("browser availability changed the shell catalog")
	}
	if _, err := os.Lstat(filepath.Join(e.home, ".meca/browser")); !os.IsNotExist(err) {
		t.Fatalf("loading definitions touched browser state: %v", err)
	}
}

func TestBrowserPreparation(t *testing.T) {
	e, project := testExecutor(t)
	settings := policy.System
	open := call("browser_action", `{"action":"open","url":"http://127.0.0.1:3000"}`)
	if _, err := e.Prepare(t.Context(), policy.Directory, open); err == nil {
		t.Fatal("directory scope allowed browser")
	}
	if _, err := e.Prepare(t.Context(), settings, open); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"site/index.html", filepath.Join(project, "site/index.html"), filepath.Join(e.project, "site/index.html")} {
		args, _ := json.Marshal(map[string]string{"action": "open", "path": path})
		preview, err := e.Prepare(t.Context(), settings, call("browser_action", string(args)))
		if err != nil || preview.Preparation().Target != "site/index.html" {
			t.Fatalf("preview: %v", err)
		}
		toolapi.Release(preview)
	}
	remote, err := e.Prepare(t.Context(), settings, call("browser_action", `{"action":"open","url":"https://example.com/docs?q=browser#intro"}`))
	if err != nil {
		t.Fatal(err)
	}
	if remote.Preparation().Target == "" {
		t.Fatal("prepared browser target missing")
	}
	if _, err := os.Stat(filepath.Join(e.home, ".meca/browser")); !os.IsNotExist(err) {
		t.Fatal("preparation eagerly created browser installation", err)
	}
	_, err = e.Prepare(t.Context(), policy.System, call("browser_action", `{"action":"fill","target":"#entry","value":"plain"}`))
	if err == nil || !strings.Contains(err.Error(), diag.Text(diag.BrowserClosed)) {
		t.Fatal("interaction before open should fail before prompting", err)
	}
	for _, args := range []string{
		`{"action":"open","url":"https://example.com/?key=provider-secret"}`,
		`{"action":"open","path":"../outside.html"}`,
		`{"action":"open","path":"/outside.html"}`,
		`{"action":"open","path":".hidden/index.html"}`,
		`{"action":"open","path":"site/index.html","url":"https://example.com"}`,
		`{"action":"open","url":"https://user:password@example.com"}`,
		`{"action":"fill","target":"#entry","value":"provider-secret"}`,
	} {
		if _, err := e.Prepare(t.Context(), settings, call("browser_action", args)); err == nil {
			t.Fatal("invalid browser input was accepted")
		}
	}
	screenshot, err := e.Prepare(t.Context(), settings, call("browser_inspect", `{"view":"screenshot"}`))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := screenshot.Execute(t.Context()); err == nil {
		t.Fatal("vision requirement ignored")
	}
}

func TestBrowserInteractionsRequireAnObservedPage(t *testing.T) {
	for _, action := range []string{"click", "fill", "press", "select", "check", "uncheck", "hover", "back", "forward", "reload", "open", "wait", "scroll", "viewport", "close"} {
		op := browserOperation{address: "https://example.com"}
		op.request.Action = action
		if err := op.checkInteractionPage(); err != nil {
			t.Fatal(action, err)
		}
		op.address = ""
		err := op.checkInteractionPage()
		if op.request.Interaction() && err == nil {
			t.Fatal("interaction accepted a missing page", action)
		}
	}
}
