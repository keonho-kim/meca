// Purpose: Bind model MCP calls to enabled revisions and classify workspace effects.
// Pattern: Native tool adapter.
// Usage: Local planning and execution use the same request-scoped registration identities.
// Related: internal/tools/local/catalog/mcp.go, internal/mcp/operations.go.
package mcptool

import (
	"context"
	"encoding/json"
	"strings"

	tool "github.com/keonho-kim/meca/internal/agent/tool"
	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	"github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/mcp"
	"github.com/keonho-kim/meca/internal/tools/codemode"
)

// DiscoveryGroup scopes reuse to metadata reads emitted together. Avoid
// decoding parameters or retaining results for ordinary single calls.
func DiscoveryGroup(ctx context.Context, calls []codemode.Call) context.Context {
	if len(calls) < 2 {
		return ctx
	}
	var seen []string
	for _, call := range calls {
		if call.Name != "mcp" {
			continue
		}
		var op struct{ Action, Server string }
		if json.Unmarshal(call.Arguments, &op) != nil || op.Action != "tools/list" && op.Action != "tools/search" {
			continue
		}
		for _, server := range seen {
			if server == op.Server || strings.HasPrefix(server, "@") || strings.HasPrefix(op.Server, "@") {
				return mcp.WithToolDiscovery(ctx)
			}
		}
		seen = append(seen, op.Server)
	}
	return ctx
}

// STDIO discovery can launch arbitrary local code. A tool's name and
// readOnlyHint are not evidence that its implementation has no effects.
func Bind(runtime *mcp.Runtime, action, key string) (mcp.Server, bool, error) {
	if action == "list" {
		if key != "" {
			return mcp.Server{}, false, fault.New(diag.InvalidArgument, diag.MCPInvalid, "list takes no server")
		}
		return mcp.Server{}, true, nil
	}
	server, err := runtime.Resolve(key)
	if err != nil {
		return mcp.Server{}, false, err
	}
	return server, server.Transport == "http" && mcp.IsRead(action), nil
}

func Execute(ctx context.Context, runtime *mcp.Runtime, action string, server mcp.Server, params json.RawMessage, fresh bool) (tool.Result, error) {
	if action == "list" {
		if len(params) > 0 {
			return tool.Result{}, fault.New(diag.InvalidArgument, diag.MCPInvalid, "list takes no server or params")
		}
		servers, err := runtime.Available()
		if err != nil {
			return tool.Result{}, err
		}
		data, err := json.Marshal(servers)
		return tool.Result{Content: data, Summary: "MCP servers"}, err
	}
	data, err := runtime.Run(ctx, mcp.Request{Action: action, Server: server, Params: params, Fresh: fresh})
	if err != nil {
		return tool.Result{}, err
	}
	var result struct {
		IsError bool `json:"isError"`
	}
	if action == "tools/call" {
		_ = json.Unmarshal(data, &result)
	}
	return tool.Result{Content: data, Failed: result.IsError, Summary: "MCP " + server.Name + " " + action}, nil
}
