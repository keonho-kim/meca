// Purpose: Register extension calls and bounded observations on one SDK client.
// Pattern: Capability adapter.
// Usage: Client construction and invoke share the extension method set.
// Related: internal/mcp/client.go, internal/mcp/interaction.go.
package mcp

import (
	"context"
	"encoding/json"
	"slices"
	"strings"

	"github.com/keonho-kim/meca/internal/platform"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

type extensionParams struct {
	sdk.ParamsBase
	Fields map[string]json.RawMessage
}

func (p *extensionParams) MarshalJSON() ([]byte, error) {
	fields := p.Fields
	if fields == nil {
		fields = map[string]json.RawMessage{}
	}
	if p.Meta != nil {
		meta, err := json.Marshal(p.Meta)
		if err != nil {
			return nil, err
		}
		fields["_meta"] = meta
	}
	return json.Marshal(fields)
}

type extensionResult struct {
	sdk.ResultBase
	Value json.RawMessage
}

func (v *extensionResult) UnmarshalJSON(b []byte) error {
	v.Value = append(v.Value[:0], b...)
	return nil
}

var extensions = []string{"tasks", "events", "skills"}

var extensionMethods = func() map[string]string {
	out := make(map[string]string)
	for _, m := range methodsCatalog {
		ext, _, _ := strings.Cut(m.Name, "/")
		if slices.Contains(extensions, ext) && m.Name != "skills/read" {
			out[m.Name] = ext
		}
	}
	return out
}()

func extension(ctx context.Context, c *sdk.ClientSession, q Request) (json.RawMessage, error) {
	ext, ok := extensionMethods[q.Action]
	if !ok {
		return nil, invalid("method")
	}
	caps := c.InitializeResult().Capabilities
	if caps == nil || caps.Extensions["io.modelcontextprotocol/"+ext] == nil {
		return nil, invalid("extension unavailable")
	}
	p := &extensionParams{}
	if len(q.Params) > 0 && json.Unmarshal(q.Params, &p.Fields) != nil {
		return nil, invalid("extension parameters")
	}
	result, err := sdk.CallCustomMethod[*extensionParams, *extensionResult](ctx, c, q.Action, p)
	if err != nil {
		return nil, err
	}
	return result.Value, nil
}

type notification struct {
	Kind string          `json:"kind"`
	Data json.RawMessage `json:"data,omitempty"`
}

func (r *Runtime) record(c *connection, kind string, params any) {
	raw, err := json.Marshal(params)
	if err != nil || len(raw) > 8192 {
		raw = nil
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if c.retired {
		return
	}
	if p, ok := params.(*sdk.ProgressNotificationParams); ok && p != nil {
		for clock := range c.active {
			if clock != nil && clock.waiting == 0 && clock.token != "" && p.ProgressToken == clock.token && (!clock.seen || p.Progress > clock.progress) {
				clock.progress, clock.seen = p.Progress, true
				clock.Activity()
			}
		}
	}
	switch kind {
	case "tools/list_changed":
		c.invalidateTools()
	case "resources/updated", "resources/list_changed":
		c.discovery.advance()
	}
	if len(c.events) == 16 {
		copy(c.events, c.events[1:])
		c.events = c.events[:15]
	}
	c.events = append(c.events, notification{kind, raw})
}

func (r *Runtime) newClient(e entry, c *connection) (*sdk.Client, error) {
	caps := &sdk.ClientCapabilities{Elicitation: &sdk.ElicitationCapabilities{Form: &sdk.FormElicitationCapabilities{}, URL: &sdk.URLElicitationCapabilities{}}}
	for _, name := range extensions {
		caps.AddExtension("io.modelcontextprotocol/"+name, nil)
	}
	if r.Apps {
		caps.AddExtension("io.modelcontextprotocol/ui", map[string]any{"mimeTypes": []string{"text/html;profile=mcp-app"}})
	}
	opts := &sdk.ClientOptions{
		Capabilities: caps,
		ElicitationHandler: func(ctx context.Context, q *sdk.ElicitRequest) (*sdk.ElicitResult, error) {
			return r.elicit(ctx, e, c, q.Params)
		},
		ToolListChangedHandler: func(_ context.Context, _ *sdk.ToolListChangedRequest) {
			r.record(c, "tools/list_changed", nil)
		},
		ResourceListChangedHandler: func(_ context.Context, _ *sdk.ResourceListChangedRequest) {
			r.record(c, "resources/list_changed", nil)
		},
		PromptListChangedHandler: func(_ context.Context, _ *sdk.PromptListChangedRequest) {
			r.record(c, "prompts/list_changed", nil)
		},
		ResourceUpdatedHandler: func(_ context.Context, q *sdk.ResourceUpdatedNotificationRequest) {
			r.record(c, "resources/updated", q.Params)
		},
		ProgressNotificationHandler: func(_ context.Context, q *sdk.ProgressNotificationClientRequest) {
			r.record(c, "progress", q.Params)
		},
		//lint:ignore SA1019 The registered servers can negotiate the SDK logging compatibility window.
		LoggingMessageHandler: func(_ context.Context, q *sdk.LoggingMessageRequest) { r.record(c, "message", q.Params) },
	}
	if e.Roots {
		//lint:ignore SA1019 Opted-in roots are still part of the official SDK compatibility window.
		caps.RootsV2 = &sdk.RootCapabilities{}
	}
	if e.Sampling {
		//lint:ignore SA1019 Support the negotiated MCP text sampling callback while servers advertise it.
		opts.CreateMessageHandler = func(ctx context.Context, q *sdk.CreateMessageRequest) (*sdk.CreateMessageResult, error) {
			return r.sample(ctx, c, q.Params)
		}
	}
	client := sdk.NewClient(&sdk.Implementation{Name: "MECA", Version: "1"}, opts)
	if e.Roots {
		//lint:ignore SA1019 The opted-in project root remains available to servers negotiating legacy roots.
		client.AddRoots(&sdk.Root{URI: platform.FileURL(r.project).String()})
	}
	for name := range extensionMethods {
		if err := sdk.AddSendingCustomMethod[*extensionParams, *extensionResult](client, name); err != nil {
			return nil, err
		}
	}
	return client, nil
}
