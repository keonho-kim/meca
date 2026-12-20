// Purpose: Connect the official Go SDK to registered MCP servers without ambient credentials.
// Pattern: Transport adapter.
// Usage: Workspace leases call connect and invoke under the server gate.
// Related: internal/mcp/runtime.go, internal/mcp/config.go.
package mcp

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"os/exec"
	"strings"
	"time"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

func newHTTPTransport() *http.Transport {
	t := http.DefaultTransport.(*http.Transport).Clone()
	t.MaxIdleConnsPerHost = 2
	t.MaxIdleConns = 4
	t.MaxConnsPerHost = 4
	t.IdleConnTimeout = 30 * time.Second
	t.MaxResponseHeaderBytes = 64 << 10
	return t
}

type authenticated struct {
	token string
	base  *http.Transport
}

func (a authenticated) RoundTrip(req *http.Request) (*http.Response, error) {
	if a.token != "" {
		req = req.Clone(req.Context())
		req.Header.Set("Authorization", "Bearer "+a.token)
	}
	res, err := a.base.RoundTrip(req)
	if err == nil {
		if res.ContentLength > 4<<20 {
			res.Body.Close()
			return nil, budget()
		}
		if req.Method == "POST" && req.Header.Get("Mcp-Method") != "subscriptions/listen" {
			res.Body = struct {
				io.Reader
				io.Closer
			}{io.LimitReader(res.Body, 4<<20), res.Body}
		}
	}
	return res, err
}

func (r *Runtime) connect(ctx context.Context, e entry, c *connection) (*sdk.ClientSession, error) {
	token, err := r.vault.Get(ctx, e.Ref, "mcp")
	if err != nil {
		return nil, err
	}
	var transport sdk.Transport
	if e.Transport == "stdio" {
		cmd := exec.Command(e.Target, e.Args...)
		cmd.Dir = r.project
		cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "HOME=" + os.Getenv("HOME"), "LANG=" + os.Getenv("LANG")}
		if e.Env != "" && token != "" {
			cmd.Env = append(cmd.Env, e.Env+"="+token)
		}
		transport = &sdk.CommandTransport{Command: cmd, TerminateDuration: time.Second, MaxLineLength: 4 << 20}
	} else {
		c.http = newHTTPTransport()
		httpTransport := &sdk.StreamableClientTransport{Endpoint: e.Target, MaxRetries: -1, HTTPClient: &http.Client{Transport: authenticated{token, c.http}, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
		if strings.HasPrefix(token, "{") {
			httpTransport.HTTPClient.Transport = authenticated{base: c.http}
			httpTransport.OAuthHandler, err = r.authorization(e, token)
			if err != nil {
				return nil, err
			}
		}
		transport = httpTransport
	}
	client, err := r.newClient(e)
	if err != nil {
		return nil, err
	}
	return client.Connect(ctx, transport, nil)
}

func request[P, R any](ctx context.Context, raw json.RawMessage, fn func(context.Context, *P) (*R, error)) (any, error) {
	var params P
	if len(raw) > 0 && json.Unmarshal(raw, &params) != nil {
		return nil, invalid("method parameters")
	}
	return fn(ctx, &params)
}

func invoke(ctx context.Context, conn *connection, q Request, token string) (any, error) {
	c := conn.session
	switch q.Action {
	case "connect", "reconnect":
		return c.InitializeResult(), nil
	case "tools/search":
		return searchTools(ctx, conn, q.Params)
	case "skills/read":
		return readSkill(ctx, c, q.Params)
	case "tools/list":
		return request(ctx, q.Params, conn.listTools)
	case "tools/call":
		var params struct {
			Name      string          `json:"name"`
			Arguments json.RawMessage `json:"arguments"`
		}
		if json.Unmarshal(q.Params, &params) != nil || params.Name == "" {
			return nil, invalid("tool name and arguments")
		}
		if len(params.Arguments) == 0 {
			params.Arguments = json.RawMessage("{}")
		}
		call := &sdk.CallToolParams{Name: params.Name, Arguments: params.Arguments}
		call.SetProgressToken(token)
		conn.toolsVersion.Add(1)
		return c.CallTool(ctx, call)
	case "prompts/list":
		return request(ctx, q.Params, c.ListPrompts)
	case "prompts/get":
		return request(ctx, q.Params, c.GetPrompt)
	case "resources/list":
		return request(ctx, q.Params, c.ListResources)
	case "resources/templates/list":
		return request(ctx, q.Params, c.ListResourceTemplates)
	case "resources/read":
		return request(ctx, q.Params, c.ReadResource)
	case "completion/complete":
		return request(ctx, q.Params, c.Complete)
	case "resources/subscribe", "resources/unsubscribe":
		var p struct {
			URI string `json:"uri"`
		}
		if json.Unmarshal(q.Params, &p) != nil || p.URI == "" {
			return nil, invalid("resource URI")
		}
		if q.Action == "resources/subscribe" {
			return true, c.Subscribe(ctx, &sdk.SubscribeParams{URI: p.URI})
		}
		return true, c.Unsubscribe(ctx, &sdk.UnsubscribeParams{URI: p.URI})
	}
	return extension(ctx, c, q)
}
