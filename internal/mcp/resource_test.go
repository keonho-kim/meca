// Purpose: Verify skill content against the registered server and enforce credential ownership on edits.
// Pattern: Local MCP SDK server and isolated settings with no provider or live credentials.
// Usage: Run go test ./internal/mcp -run TestResource.
// Related: internal/mcp/client.go, internal/mcp/discovery.go, internal/mcp/config.go.
package mcp_test

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/keonho-kim/meca/internal/mcp"
)

type manifestQuery struct {
	sdk.ParamsBase
	URI string `json:"uri"`
}
type manifestReply struct {
	sdk.ResultBase
	URI       string           `json:"uri"`
	Resources []map[string]any `json:"resources"`
}

func TestResourceOwnership(t *testing.T) {
	const uri = "skill://manual/SKILL.md"
	const text = "local instructions"
	digest := fmt.Sprintf("sha256:%x", sha256.Sum256([]byte(text)))
	peer := sdk.NewServer(&sdk.Implementation{Name: "manual", Version: "1"}, &sdk.ServerOptions{Capabilities: &sdk.ServerCapabilities{Extensions: map[string]any{"io.modelcontextprotocol/skills": map[string]any{}}}})
	err := sdk.AddReceivingCustomMethod(peer, "skills/get", func(_ context.Context, _ *sdk.ServerSession, p *manifestQuery) (*manifestReply, error) {
		return &manifestReply{URI: p.URI, Resources: []map[string]any{{"uri": uri, "size": len(text), "digest": digest}}}, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	var reads atomic.Int32
	var changed atomic.Bool
	peer.AddResource(&sdk.Resource{Name: "manual", URI: uri}, func(_ context.Context, _ *sdk.ReadResourceRequest) (*sdk.ReadResourceResult, error) {
		reads.Add(1)
		body := text
		if changed.Load() {
			body = strings.ToUpper(text)
		}
		return &sdk.ReadResourceResult{Contents: []*sdk.ResourceContents{{URI: uri, Text: body}}}, nil
	})
	peer.AddPrompt(&sdk.Prompt{Name: "intro"}, func(_ context.Context, _ *sdk.GetPromptRequest) (*sdk.GetPromptResult, error) {
		return &sdk.GetPromptResult{Messages: []*sdk.PromptMessage{{Role: "user", Content: &sdk.TextContent{Text: "welcome"}}}}, nil
	})
	mux := http.NewServeMux()
	mux.Handle("/", sdk.NewStreamableHTTPHandler(func(*http.Request) *sdk.Server { return peer }, nil))
	mux.HandleFunc("/server-card", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "" || r.Header.Get("Cookie") != "" {
			t.Error("private session used for public metadata")
		}
		fmt.Fprint(w, `{"name":"public-manual"}`)
	})
	app := registerPeer(t, mux, mcp.Server{Name: "manual", Roots: true}, "local-test-only")
	s := app.server
	call := func(action string, params any) (string, error) {
		body, err := json.Marshal(params)
		if err != nil {
			t.Fatal(err)
		}
		reply, err := app.Run(t.Context(), mcp.Request{Action: action, Server: s, Params: body})
		return string(reply), err
	}
	for _, tc := range []struct {
		action, want string
		args         map[string]string
	}{
		{"server-card", "public-manual", nil},
		{"connect", "manual", nil}, {"resources/list", uri, nil}, {"resources/read", text, map[string]string{"uri": uri}},
		{"prompts/list", "intro", nil}, {"prompts/get", "welcome", map[string]string{"name": "intro"}},
		{"skills/read", text, map[string]string{"uri": uri, "digest": digest}}, {"reconnect", "manual", nil},
	} {
		if tc.args == nil {
			tc.args = map[string]string{}
		}
		reply, err := call(tc.action, tc.args)
		if err != nil || !strings.Contains(reply, tc.want) {
			t.Fatalf("%s did not return the advertised item: %v", tc.action, err)
		}
	}
	if _, err := call("skills/read", map[string]string{"uri": uri, "digest": "unlisted"}); err == nil || reads.Load() != 2 {
		t.Fatal("read an unlisted file")
	}
	changed.Store(true)
	if _, err := call("skills/read", map[string]string{"uri": uri, "digest": digest}); err == nil {
		t.Fatal("accepted changed resource with the same length")
	}
	if _, err := call("disconnect", nil); err != nil {
		t.Fatal(err)
	}
	s.Target += "/different"
	if _, err := app.Run(t.Context(), mcp.Request{Action: "save", Server: s}); err == nil {
		t.Fatal("moved a credential to a new destination")
	}
	if _, err := app.Run(t.Context(), mcp.Request{Action: "save", Server: s, ClearSecret: true}); err != nil {
		t.Fatal(err)
	}
	if _, err := call("resources/list", map[string]string{}); err == nil {
		t.Fatal("stale registration retained access")
	}
}
