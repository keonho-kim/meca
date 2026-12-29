// Purpose: Expose only the Swarm controls available to this script.
// Pattern: Shared TS7, catalog and workerd contract.
// Usage: Team-local operations use the ordinary dispatch path.
// Related: internal/tools/codemode/bridge.go, internal/agent/run/channel.go.
package codemode

import (
	"bytes"
	"context"
	"encoding/json"
	"strconv"
	"strings"

	"github.com/keonho-kim/meca/internal/agent/tool"
	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	"github.com/keonho-kim/meca/internal/diagnostics/fault"
)

type Role uint8

const (
	Parent Role = iota + 1
	Child
)

func (r Role) hasHistory() bool { return r != Parent }

func (r Role) declarations() string {
	const base = `type SwarmRoster=Record<number,{state:string;mode:"single"|"team";members:string[];receivedThrough?:Record<string,string>`
	switch r {
	case Parent:
		return base + "}>;\n"
	case Child:
		return base + ";batch?:number[]}>;\n"
	}
	return ""
}

var receipt = tool.RecordShape(tool.Field("ref?", "string"), tool.Field("count", "number"), tool.Field("current?", "SwarmRoster")).Status(`"queued"|"unavailable"`)

func channelAction(input, help string, result tool.ResultShape) tool.Definition {
	return tool.Definition{Name: "swarm", Native: true, ArgumentType: input, Description: help, Returns: result}
}

const statusInput = `{action:"status";task?:number}`

var (
	roster        = tool.ValueShape{Type: "SwarmRoster"}.Result()
	parentActions = []tool.Definition{
		channelAction(statusInput, "Task contacts and delivery receipts, keyed by task number.", roster),
		channelAction(`{action:"instruct";message:string;share?:string[]}&({task:number;to?:never}|{to:string|string[];task?:never})`, "Address a task or its members. Forward granted references with share. queued means sent, receivedThrough confirms delivery.", receipt),
	}
	childActions = []tool.Definition{
		channelAction(statusInput, "Your task and any batch numbers.", roster),
		channelAction(`{action:"ask";message:string;share?:string[]}`, "Ask the parent only when blocked. Final answers are delivered automatically.", receipt),
		channelAction(`{action:"share";task:number;message:string;share?:string[]}`, "Send evidence to another task. Only forward granted refs.", receipt),
	}
)

func (r Role) channelActions() []tool.Definition {
	switch r {
	case Parent:
		return parentActions
	case Child:
		return childActions
	}
	return nil
}

type Channel func(context.Context, int, Request) (any, error)
type Request struct {
	Share   []string        `json:"share,omitempty"`
	Action  string          `json:"action"`
	To      json.RawMessage `json:"to"`
	Message string          `json:"message"`
	Task    int             `json:"task"`
	Targets []string        `json:"-"`
}

func (r *Request) valid(raw string, role Role) bool {
	dec := json.NewDecoder(bytes.NewBufferString(raw))
	dec.DisallowUnknownFields()
	if dec.Decode(r) != nil {
		return false
	}
	if (role == Child || role == Parent) && r.Action == "status" {
		return r.Share == nil && r.Task >= 0 && r.To == nil && r.Message == ""
	}
	if strings.TrimSpace(r.Message) == "" {
		return false
	}
	if role == Child {
		if r.To != nil {
			return false
		}
		switch {
		case r.Action == "ask" && r.Task == 0:
			r.Targets = []string{"parent"}
		case r.Action == "share" && r.Task > 0:
			r.Targets = []string{strconv.Itoa(r.Task)}
		default:
			return false
		}
		return true
	}
	if role != Parent || r.Action != "instruct" {
		return false
	}
	if r.Task != 0 {
		if r.Task < 1 || r.To != nil {
			return false
		}
		r.Targets = []string{strconv.Itoa(r.Task)}
		return true
	}
	var name string
	if json.Unmarshal(r.To, &name) == nil && name != "" {
		r.Targets = []string{name}
	} else if json.Unmarshal(r.To, &r.Targets) != nil || len(r.Targets) == 0 {
		return false
	}
	for _, target := range r.Targets {
		if strings.TrimSpace(target) == "" || target == "parent" {
			return false
		}
		if _, err := strconv.Atoi(target); err == nil {
			return false
		}
	}
	return true
}

func (c Channel) binding(ctx context.Context, role Role) func([]any) (any, error) {
	n := 0
	return func(args []any) (any, error) {
		if len(args) != 1 || n >= MaxCalls {
			return nil, fault.Errorf(diag.CodeInvalidBridge)
		}
		raw, ok := args[0].(string)
		var req Request
		if !ok || len(raw) > MaxResultBytes || !req.valid(raw, role) {
			return nil, fault.Errorf(diag.BoardInvalidPost)
		}
		n++
		if c == nil {
			return nil, fault.Errorf(diag.SwarmUnavailable)
		}
		return c(ctx, n, req)
	}
}
