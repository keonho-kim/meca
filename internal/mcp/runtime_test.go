// Purpose: Exercise registration, lazy SDK discovery, execution and revocation against a local server.
// Pattern: Offline HTTP integration scenario.
// Usage: go test ./internal/mcp.
// Related: internal/mcp/runtime.go, internal/mcp/config.go.
package mcp_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/keonho-kim/meca/internal/config/credentials"
	"github.com/keonho-kim/meca/internal/config/credentials/credentialtest"
	"github.com/keonho-kim/meca/internal/mcp"
)

type registeredPeer struct {
	*mcp.Runtime
	server  mcp.Server
	vault   *credentials.Vault
	project string
}

// Each scenario owns its resource handlers and transport capabilities.
// Settings, token storage, SDK connection and listener share one lifetime.
func registerPeer(t *testing.T, handler http.Handler, spec mcp.Server, secret string) registeredPeer {
	t.Helper()
	httpServer := httptest.NewServer(handler)
	t.Cleanup(httpServer.Close)
	spec.Scope, spec.Transport, spec.Target = "project", "http", httpServer.URL
	vault := &credentials.Vault{State: t.TempDir(), Keys: &credentialtest.Memory{}}
	project := t.TempDir()
	app := mcp.New(vault.State, project, vault)
	t.Cleanup(func() {
		if err := app.Close(); err != nil {
			t.Error(err)
		}
	})
	if _, err := app.Run(t.Context(), mcp.Request{Action: "save", Server: spec, Secret: secret}); err != nil {
		t.Fatal(err)
	}
	saved, err := app.Resolve(spec.Name)
	if err != nil {
		t.Fatal(err)
	}
	spec.Revision = saved.Revision
	return registeredPeer{app, spec, vault, project}
}

func TestRegisteredServer(t *testing.T) {
	peer := sdk.NewServer(&sdk.Implementation{Name: "fixture", Version: "1"}, nil)
	type input struct {
		Text string `json:"text"`
	}
	sdk.AddTool(peer, &sdk.Tool{Name: "echo"}, func(_ context.Context, _ *sdk.CallToolRequest, in input) (*sdk.CallToolResult, input, error) {
		return nil, in, nil
	})
	var reads atomic.Int32
	peer.AddReceivingMiddleware(func(next sdk.MethodHandler) sdk.MethodHandler {
		return func(ctx context.Context, method string, req sdk.Request) (sdk.Result, error) {
			if method == "tools/list" {
				reads.Add(1)
			}
			return next(ctx, method, req)
		}
	})
	handler := sdk.NewStreamableHTTPHandler(func(*http.Request) *sdk.Server { return peer }, nil)
	var count atomic.Int32
	const key = "probe-credential-234"
	listener := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		count.Add(1)
		if r.Header.Get("Authorization") != "Bearer "+key {
			w.WriteHeader(401)
			return
		}
		handler.ServeHTTP(w, r)
	})
	app := registerPeer(t, listener, mcp.Server{Name: "sample"}, key)
	s := app.server
	ctx := mcp.WithToolDiscovery(t.Context())
	run := func(q mcp.Request) string {
		t.Helper()
		raw, err := app.Run(ctx, q)
		if err != nil || strings.Contains(string(raw), key) {
			t.Fatalf("%s failed or leaked a secret: %v", q.Action, err)
		}
		return string(raw)
	}
	var list []mcp.Server
	if json.Unmarshal([]byte(run(mcp.Request{Action: "list"})), &list) != nil || len(list) != 1 || count.Load() != 0 {
		t.Fatal("registration must be offline")
	}
	var inspector struct {
		Servers []mcp.Server
		Methods []string
	}
	if json.Unmarshal([]byte(run(mcp.Request{Action: "catalog"})), &inspector) != nil || len(inspector.Servers) != 1 || !slices.Contains(inspector.Methods, "tools/list") || count.Load() != 0 {
		t.Fatal("offline inspector catalog unavailable")
	}
	s = list[0]
	choices, err := app.Available()
	if err != nil || len(choices) != 1 {
		t.Fatal("missing enabled registration", err)
	}
	resolved, err := app.Resolve(s.Name)
	if err != nil || resolved.Revision != s.Revision || app.EnabledNames() != s.Name {
		t.Fatal("registration mismatch", err)
	}
	search := mcp.Request{Action: "tools/search", Server: resolved, Params: json.RawMessage(`{"query":"echo unknown"}`)}
	hits := run(search)
	if !strings.Contains(hits, "echo") || !strings.Contains(hits, `"partialMatch":true`) {
		t.Fatal("missing related tool for an over-specific query")
	}
	search.Params = json.RawMessage(`{"query":"text"}`)
	var results struct{ Tools []sdk.Tool }
	if json.Unmarshal([]byte(run(search)), &results) != nil || len(results.Tools) != 1 || results.Tools[0].Name != "echo" {
		t.Fatal("input name did not match echo")
	}
	search.Params = json.RawMessage(`{"query":"missing"}`)
	if !strings.Contains(run(search), `"alternatives":[`) {
		t.Fatal("small catalog unavailable after a miss")
	}
	if !strings.Contains(run(mcp.Request{Action: "tools/list", Server: s}), "echo") || reads.Load() != 1 {
		t.Fatal("search and list should share one server read in a discovery group")
	}
	q := mcp.Request{Action: "tools/call", Server: s, Params: json.RawMessage(`{"name":"echo","arguments":{"text":"hello"}}`)}
	if !strings.Contains(run(q), "hello") {
		t.Fatal("missing result")
	}
	if err := app.vault.Remember("protected-A&B"); err != nil {
		t.Fatal(err)
	}
	q.Params = json.RawMessage(`{"name":"echo","arguments":{"text":"protected-A&B"}}`)
	var decoded struct{ StructuredContent input }
	if json.Unmarshal([]byte(run(q)), &decoded) != nil || decoded.StructuredContent.Text != "[redacted]" {
		t.Fatal("escaped credential in structured result")
	}
	// A large inactive registration must not hide the active server or
	// prevent reloading its original launch arguments for editing.
	large := mcp.Server{Name: "large", Transport: "stdio", Target: "fixture", Scope: "project", Disabled: true}
	for range 64 {
		large.Args = append(large.Args, strings.Repeat("x", 4096))
	}
	run(mcp.Request{Action: "save", Server: large})
	if _, err := app.Resolve(s.Name); err != nil {
		t.Fatal(err)
	}
	if json.Unmarshal([]byte(run(mcp.Request{Action: "list"})), &list) != nil || len(list) != 2 || !slices.Equal(list[1].Args, large.Args) {
		t.Fatal("launch arguments lost")
	}
	other := mcp.Server{Name: s.Name, Transport: "http", Target: s.Target, Scope: "global"}
	run(mcp.Request{Action: "save", Server: other})
	if _, err := app.Resolve(s.Name); err == nil {
		t.Fatal("name collision selected a registration")
	}
	if exact, err := app.Resolve(choices[0].ID); err != nil || exact.Revision != s.Revision {
		t.Fatal("explicit selection failed", err)
	}
	run(mcp.Request{Action: "remove", Server: s})
	if _, err := app.Resolve(choices[0].ID); err == nil {
		t.Fatal("removed registration still resolves")
	}
	if _, err := app.Run(t.Context(), q); err == nil {
		t.Fatal("removed server executed")
	}
}
