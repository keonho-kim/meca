// Purpose: Exercise concurrent peer calls on a real shared SDK connection.
// Pattern: Channel barriers over an isolated Streamable HTTP server.
// Usage: go test -race ./internal/mcp -run TestPeerCalls.
// Related: internal/mcp/admission.go, internal/mcp/discovery.go.
package mcp_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/keonho-kim/meca/internal/agent/tool"
	"github.com/keonho-kim/meca/internal/config/credentials"
	"github.com/keonho-kim/meca/internal/config/credentials/credentialtest"
	"github.com/keonho-kim/meca/internal/mcp"
	"github.com/keonho-kim/meca/internal/policy"
	"github.com/keonho-kim/meca/internal/tools/local"
	"github.com/keonho-kim/meca/internal/tools/workspacegate"
)

func TestPeerCalls(t *testing.T) {
	peer := sdk.NewServer(&sdk.Implementation{Name: "fixture", Version: "1"}, nil)
	type input struct {
		Text string `json:"text"`
	}
	entered := make(chan string, 4)
	release := make(chan struct{})
	for _, name := range []string{"lookup", "update"} {
		sdk.AddTool(peer, &sdk.Tool{Name: name, Annotations: &sdk.ToolAnnotations{ReadOnlyHint: name == "lookup"}}, func(ctx context.Context, _ *sdk.CallToolRequest, in input) (*sdk.CallToolResult, input, error) {
			entered <- in.Text
			select {
			case <-ctx.Done():
				return nil, input{}, ctx.Err()
			case <-release:
				return nil, in, nil
			}
		})
	}
	server := httptest.NewServer(sdk.NewStreamableHTTPHandler(func(*http.Request) *sdk.Server { return peer }, &sdk.StreamableHTTPOptions{Stateless: true}))
	defer server.Close()
	state, root := t.TempDir(), t.TempDir()
	vault := &credentials.Vault{State: state, Keys: &credentialtest.Memory{}}
	app := mcp.New(state, root, vault)
	defer app.Close()
	ctx, stop := context.WithTimeout(t.Context(), 10*time.Second)
	defer stop()
	unblock := sync.OnceFunc(func() { close(release) })
	defer unblock()
	s := mcp.Server{Name: "shared", Scope: "project", Transport: "http", Target: server.URL}
	if _, err := app.Run(ctx, mcp.Request{Action: "save", Server: s}); err != nil {
		t.Fatal(err)
	}
	s, err := app.Resolve(s.Name)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := app.Run(ctx, mcp.Request{Server: s, Action: "tools/search", Params: json.RawMessage(`{"query":"lookup"}`)}); err != nil {
		t.Fatal(err)
	}
	var gate workspacegate.Gate
	lookup := func(name, text string) tool.Call {
		body, _ := json.Marshal(map[string]any{"action": "tools/call", "params": map[string]any{"name": name, "arguments": input{text}}, "server": s.Name})
		return tool.Call{Name: "mcp", ID: text, Arguments: body}
	}
	alice, bob, write := lookup("lookup", "alice"), lookup("lookup", "bob"), lookup("update", "write")
	call := func(ctx context.Context, request tool.Call) <-chan error {
		worker, err := local.NewExecutor(root, t.TempDir(), state, vault.Redact, local.Options{MCP: app})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = worker.Close() })
		if request.ID == "alice" {
			plan, err := worker.ParallelBatch(ctx, policy.System, nil, []tool.Call{alice, bob, write}, 4)
			if err != nil || plan.Count != 2 {
				t.Fatal("expected only the two lookups to overlap", plan, err)
			}
		}
		done := make(chan error, 1)
		go func() {
			ctx, release := workspacegate.Bind(tool.WithSession(ctx, request.ID), &gate)
			defer release()
			prepared, err := worker.Prepare(ctx, policy.System, request)
			if err == nil {
				result, execErr := prepared.Execute(ctx)
				err = execErr
				if err == nil && !strings.Contains(string(result.Content), request.ID) {
					err = fmt.Errorf("wrong reply for %s", request.ID)
				}
			}
			done <- err
		}()
		return done
	}
	receive := func() string {
		t.Helper()
		select {
		case name := <-entered:
			return name
		case <-ctx.Done():
			t.Fatal("independent requests failed to overlap")
			return ""
		}
	}
	first, cancel := context.WithCancel(ctx)
	defer cancel()
	a := call(first, alice)
	if receive() != "alice" {
		t.Fatal("wrong first call")
	}
	b := call(ctx, bob)
	if receive() != "bob" {
		t.Fatal("wrong peer call")
	}
	cancel()
	if err := <-a; err == nil {
		t.Fatal("cancelled call succeeded")
	}
	writer := call(ctx, write)
	unblock()
	if err := <-b; err != nil {
		t.Fatal(err)
	}
	if receive() != "write" {
		t.Fatal("missing update")
	}
	if err := <-writer; err != nil {
		t.Fatal(err)
	}
	if app.Parallel(s, "tools/call", json.RawMessage(`{"name":"lookup"}`)) {
		t.Fatal("a mutation retained the old tool hints")
	}
}
