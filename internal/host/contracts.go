// Purpose: Define bounded host registration, delivery and ordered response values.
// Pattern: External execution protocol contracts.
// Usage: HTTP/RPC adapters and model/tool consumers exchange these values.
// Related: internal/host/registry.go, internal/host/calls.go.
package host

import (
	"context"
	"time"

	tool "github.com/keonho-kim/meca/internal/agent/tool"
	"github.com/keonho-kim/meca/internal/provider/connection"
)

const (
	Protocol         = "meca.host.v2"
	MaxCalls         = 16
	MaxPayloadBytes  = 64 << 20
	MaxEventBytes    = 8 << 20
	MaxRetainedBytes = 128 << 20
	MaxSequences     = 16384
)

type Model struct {
	Ref             string               `json:"ref"`
	Source          string               `json:"source"`
	Info            connection.ModelInfo `json:"info"`
	Streaming       bool                 `json:"streaming"`
	Tools           bool                 `json:"tools"`
	TokenComparison bool                 `json:"token_comparison"`
}
type Registration struct {
	Key      string            `json:"key,omitempty"`
	Protocol string            `json:"protocol"`
	App      string            `json:"app"`
	Version  string            `json:"version"`
	Replace  string            `json:"replace,omitempty"`
	Models   []Model           `json:"models,omitempty"`
	Tools    []tool.Definition `json:"tools,omitempty"`
}
type Connection struct {
	ID              string `json:"id"`
	Protocol        string `json:"protocol"`
	App             string `json:"app"`
	Version         string `json:"version"`
	MaxCalls        int    `json:"max_calls"`
	MaxPayloadBytes int    `json:"max_payload_bytes"`
	MaxEventBytes   int    `json:"max_event_bytes"`
}
type Envelope struct {
	Cursor     uint64    `json:"cursor,string"`
	Call       string    `json:"call"`
	Kind       string    `json:"kind"`
	Connection string    `json:"connection"`
	Scope      Scope     `json:"scope"`
	Deadline   time.Time `json:"deadline,omitzero"`
	Payload    []byte    `json:"payload,omitempty"`
}
type Scope struct{ Workspace, Session, Task, Agent string }
type scopeKey struct{}

func WithScope(ctx context.Context, scope Scope) context.Context {
	return context.WithValue(ctx, scopeKey{}, scope)
}

type Response struct {
	Connection string `json:"connection"`
	Call       string `json:"call"`
	Sequence   uint64 `json:"sequence,string"`
	Kind       string `json:"kind"`
	Payload    []byte `json:"payload,omitempty"`
}

// Context is request data, never a policy or browser permission grant.
type Context struct {
	App          string `json:"app"`
	Revision     string `json:"revision"`
	Instructions string `json:"instructions,omitempty"`
	Selection    []byte `json:"selection,omitempty"`
	ToolVersion  string `json:"tool_version,omitempty"`
	ExternalOnly bool   `json:"external_only,omitempty"`
}
