// Purpose: Define bounded TypeScript execution and its host call boundary.
// Pattern: Adapter contracts.
// Usage: The agent runtime supplies Dispatch; the embedded VM exchanges JSON values only.
// Related: internal/tools/codemode/engine.go, internal/agent/run/codemode.go.
package codemode

import (
	"context"
	"encoding/json"
	"time"

	"github.com/keonho-kim/meca/internal/agent/tool"
)

const (
	Name               = "codemode"
	MaxCodeBytes       = 1 << 20
	MaxArgumentBytes   = 4 << 20
	MaxResultBytes     = MaxArgumentBytes
	MaxFallbackBytes   = MaxResultBytes
	MaxErrorBytes      = 16 << 10
	MaxToolResultBytes = 8 << 20
	MaxCalls           = 4096
	MaxPending         = 32
	MaxEvaluationTime  = 10 * time.Second
)

// Program is a single TypeScript async function body.
type Program struct {
	// Observe collects auxiliary results outside native tool dispatch.
	Observe   func(string, string, json.RawMessage) error `json:"-"`
	AgentName string                                      `json:"-"`
	Role      Role                                        `json:"-"`
	Channel   Channel                                     `json:"-"`
	Code      string                                      `json:"code"`
	Redact    func(string) string                         `json:"-"`
	History   History                                     `json:"-"`
	Directory string                                      `json:"-"`
}

type Call struct {
	Continuation bool
	ID           int
	Name         string
	Arguments    json.RawMessage
}

type Reply struct {
	Value json.RawMessage `json:"value"`
	Error string          `json:"error,omitempty"`
}

// Deliver settles one committed call and returns newly requested host calls.
// The dispatcher invokes it only on its serial owner, never from a worker.
type Deliver func(int, Reply) ([]Call, error)

// Dispatch owns every started operation until it has recorded and joined it,
// including when delivery fails or cancellation stops JavaScript execution.
type Dispatch func(context.Context, []Call, Deliver) error

type Result struct {
	History        tool.HistoryUsage
	Console        json.RawMessage
	StdoutSegments []StdoutSegment
	Problem        *Problem
	Value          json.RawMessage
	Calls          int
	ToolRejected   bool // A host rejection escaped the script without being handled.
	Defined        bool // The fulfilled value was not JavaScript undefined; null is defined.
}
