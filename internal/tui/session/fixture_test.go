// Purpose: Supply screen-only fixtures and isolated persistence fixtures to terminal behavior tests.
// Pattern: Layered test setup at I/O boundaries.
// Usage: Rendering and input tests use screenFixture; request and restore tests use fixture.
// Related: internal/tui/session/app_test.go, internal/tui/session/state.go, internal/tui/session/app.go.
package session

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"github.com/gdamore/tcell/v3"
	"github.com/gdamore/tcell/v3/vt"

	"github.com/keonho-kim/meca/internal/agent/model"
	"github.com/keonho-kim/meca/internal/agent/prompt"
	"github.com/keonho-kim/meca/internal/config"
	"github.com/keonho-kim/meca/internal/config/credentials"
	"github.com/keonho-kim/meca/internal/config/credentials/credentialtest"
	"github.com/keonho-kim/meca/internal/provider/connection"
	"github.com/keonho-kim/meca/internal/provider/httpclient"
	storagesession "github.com/keonho-kim/meca/internal/storage/session"
	"github.com/keonho-kim/meca/internal/storage/sqlite/sqlitetest"
	"github.com/keonho-kim/meca/internal/tools/local"
	"github.com/keonho-kim/meca/internal/tui/viewport"
)

func screenFixture(t testing.TB) *app {
	t.Helper()
	home, root := t.TempDir(), t.TempDir()
	state := filepath.Join(home, ".meca")
	a := terminalFixture(t, Options{
		Home: home, State: state, Config: config.Defaults(),
		Session: storagesession.Session{ID: "screen-test", ProjectRoot: root, DisplayRoot: root},
		Vault:   &credentials.Vault{State: state, Keys: &credentialtest.Memory{}},
	})
	a.chat.historyEnd = true
	return a
}

func fixture(t testing.TB) *app {
	t.Helper()
	home, root := t.TempDir(), t.TempDir()
	state := filepath.Join(home, ".meca")
	configuration, err := config.Load(state)
	if err != nil {
		t.Fatal(err)
	}
	store := sqlitetest.NewStore(t, filepath.Join(state, "sessions"), root)
	vault := &credentials.Vault{State: state, Keys: &credentialtest.Memory{}}
	tools, err := local.NewExecutor(root, home, state, vault.Redact, local.Options{RedactRange: vault.RedactRange, RedactionVersion: vault.RedactionVersion})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := tools.Close(); err != nil {
			t.Error(err)
		}
	})
	return terminalFixture(t, Options{
		Home: home, State: state, Config: configuration,
		Store: store, Session: store.Session(), Tools: tools, Skills: tools.Skills(), Files: tools.Files, Vault: vault,
		LoadPrompts: func() (prompt.Templates, error) { return prompt.Defaults(), nil },
		UpdateConfig: func(ctx context.Context, apply func(*config.Config)) (config.Config, error) {
			return config.Update(ctx, state, apply)
		},
	})
}

func terminalFixture(t testing.TB, opts Options) *app {
	t.Helper()
	terminal := vt.NewMockTerm(vt.MockOptSize{X: 80, Y: 24})
	screen, err := tcell.NewTerminfoScreenFromTty(terminal)
	if err != nil {
		t.Fatal(err)
	}
	if err := screen.Init(); err != nil {
		t.Fatal(err)
	}
	screen.SetSize(80, 24)
	t.Cleanup(screen.Fini)
	ctx, cancel := context.WithCancel(context.Background())
	a := &app{
		opts: opts, ctx: ctx, cancel: cancel, screen: screen, page: "chat",
		chat: chatState{output: viewport.View{Follow: true, Collapsed: true}}, events: make(chan notice, 32),
	}
	a.chat.output.AutoCollapseThinking = opts.Config.UI.AutoCollapseThinking
	t.Cleanup(a.shutdown)
	return a
}

// The terminal fixture's shutdown owns the client, including cancellation paths.
func connectFixture(t testing.TB, a *app, endpoint, model string) {
	t.Helper()
	useProvider(t, a, connection.OpenRouter, endpoint, connection.Selection{Model: model})
}

func useProvider(t testing.TB, a *app, kind connection.ProviderKind, endpoint string, selection connection.Selection) {
	t.Helper()
	conn, err := connection.New(kind, endpoint)
	if err != nil {
		t.Fatal(err)
	}
	client, err := httpclient.NewClient(conn, "")
	if err != nil {
		t.Fatal(err)
	}
	a.connection.client = client
	if selection.Details != nil {
		if err := client.BindModel(*selection.Details); err != nil {
			t.Fatal(err)
		}
	}
	selection.Connection = conn
	a.connection.selection = selection
}

// press sends individual unmodified key events in order. A single rune
// event may contain a whole grapheme or text from the terminal.
func (a *app) press(keys ...tcell.Key) {
	for _, key := range keys {
		a.keyEvent(tcell.NewEventKey(key, "", 0))
	}
}

func (a *app) runes(text string) {
	a.keyEvent(tcell.NewEventKey(tcell.KeyRune, text, 0))
}

// serveChat wires the real provider transport. Cancel the producer and join
// the session worker before the test server waits for outstanding requests.
func serveChat(t *testing.T, a *app, modelID string, respond func(http.ResponseWriter, *http.Request, []model.Message)) {
	t.Helper()
	ctx, cancel := context.WithTimeout(a.ctx, 15*time.Second)
	a.ctx = ctx
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var request struct{ Messages []model.Message }
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Error(err)
			return
		}
		if len(request.Messages) == 0 {
			t.Error("missing conversation")
			return
		}
		respond(w, r, request.Messages)
	}))
	t.Cleanup(func() { cancel(); a.workers.Wait(); server.Close() })
	connectFixture(t, a, server.URL, modelID)
}

func answerChat(t *testing.T, w http.ResponseWriter, text string) {
	t.Helper()
	w.Header().Set("Content-Type", "application/json")
	choice := map[string]any{"message": map[string]string{"content": text}, "finish_reason": "stop"}
	if err := json.NewEncoder(w).Encode(map[string]any{"choices": []any{choice}}); err != nil {
		t.Error(err)
	}
}
