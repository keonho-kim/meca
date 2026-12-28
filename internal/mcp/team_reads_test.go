// Purpose: Verify Team read reuse, independent checks and invalidation on a shared connection.
// Pattern: Offline SDK server with numbered observations.
// Usage: go test -race ./internal/mcp -run TestTeamReads.
// Related: internal/mcp/operations.go, internal/mcp/team_reads.go.
package mcp_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/keonho-kim/meca/internal/agent/tool"
	"github.com/keonho-kim/meca/internal/config/credentials"
	"github.com/keonho-kim/meca/internal/config/credentials/credentialtest"
	"github.com/keonho-kim/meca/internal/mcp"
)

func TestTeamReads(t *testing.T) {
	const secret = "fixture-credential-234"
	type query struct {
		Store string `json:"store"`
		Day   int    `json:"day"`
	}
	type observation struct {
		Sequence int32  `json:"sequence"`
		Secret   string `json:"secret"`
	}
	var calls atomic.Int32
	server := sdk.NewServer(&sdk.Implementation{Name: "fixture", Version: "1"}, nil)
	for _, name := range []string{"lookup", "update"} {
		sdk.AddTool(server, &sdk.Tool{Name: name, Annotations: &sdk.ToolAnnotations{ReadOnlyHint: name == "lookup"}},
			func(_ context.Context, _ *sdk.CallToolRequest, q query) (*sdk.CallToolResult, observation, error) {
				n := calls.Add(1)
				if q.Store == "missing" {
					return nil, observation{}, errors.New("missing store")
				}
				return nil, observation{n, secret}, nil
			})
	}
	httpServer := httptest.NewServer(sdk.NewStreamableHTTPHandler(func(*http.Request) *sdk.Server {
		return server
	}, &sdk.StreamableHTTPOptions{Stateless: true}))
	defer httpServer.Close()
	vault := &credentials.Vault{State: t.TempDir(), Keys: &credentialtest.Memory{}}
	if err := vault.Remember(secret); err != nil {
		t.Fatal(err)
	}
	app := mcp.New(vault.State, t.TempDir(), vault)
	defer app.Close()
	s := mcp.Server{Name: "sample", Scope: "project", Transport: "http", Target: httpServer.URL}
	if _, err := app.Run(t.Context(), mcp.Request{Action: "save", Server: s}); err != nil {
		t.Fatal(err)
	}
	s, err := app.Resolve(s.Name)
	if err != nil {
		t.Fatal(err)
	}
	discover := func() {
		t.Helper()
		if _, err := app.Run(t.Context(), mcp.Request{Action: "tools/list", Server: s}); err != nil {
			t.Fatal(err)
		}
	}
	discover()

	var team, other mcp.TeamReads
	changed := make(chan struct{})
	peer := func(room *mcp.TeamReads, id string) context.Context {
		return room.WithPeer(tool.WithSession(t.Context(), id), func() (<-chan struct{}, error) { return changed, nil })
	}
	alice, bob, carol := peer(&team, "alice"), peer(&team, "bob"), peer(&team, "carol")
	const east = `{"name":"lookup","arguments":{"store":"east","day":1}}`
	const west = `{"name":"lookup","arguments":{"store":"west","day":1}}`
	const next = `{"name":"lookup","arguments":{"store":"east","day":2}}`
	const missing = `{"name":"lookup","arguments":{"store":"missing","day":1}}`
	const update = `{"name":"update","arguments":{"store":"west","day":1}}`
	call := func(ctx context.Context, params string, fresh, reused bool, seq int32) {
		t.Helper()
		raw, err := app.Run(ctx, mcp.Request{Action: "tools/call", Server: s, Params: json.RawMessage(params), Fresh: fresh})
		var got struct {
			Reused, IsError   bool
			StructuredContent observation
		}
		if err != nil || json.Unmarshal(raw, &got) != nil || bytes.Contains(raw, []byte(secret)) {
			t.Fatalf("invalid or unmasked result: %v", err)
		}
		if calls.Load() != seq || got.Reused != reused || got.IsError != (params == missing) {
			t.Fatalf("server calls=%d, reused=%v, failed=%v", calls.Load(), got.Reused, got.IsError)
		}
		if !got.IsError && got.StructuredContent != (observation{seq, "[redacted]"}) {
			t.Fatal("stale or incorrectly masked observation")
		}
	}
	call(alice, east, false, false, 1)
	call(bob, `{"name":"lookup","arguments":{"day":1,"store":"east"}}`, false, true, 1)
	call(carol, east, true, false, 2)
	call(alice, west, false, false, 3)
	call(bob, west, false, true, 3)
	call(peer(&other, "dan"), west, false, false, 4)
	call(bob, west, false, false, 5)
	call(alice, next, false, false, 6)
	close(changed)
	changed = make(chan struct{})
	call(bob, next, false, false, 7)
	call(alice, missing, false, false, 8)
	call(bob, missing, false, false, 9)
	call(alice, update, false, false, 10)
	call(bob, update, false, false, 11)
	discover()
	call(carol, next, false, false, 12)
}
