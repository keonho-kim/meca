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

const receipt = `ToolResult<{ref?:string;count:number;current?:SwarmRoster},"queued"|"unavailable">`

type channelAction struct{ args, result, help string }

var (
	instructAction = channelAction{`{action:"instruct";message:string;share?:string[]}&({task:number;to?:never}|{to:string|string[];task?:never})`, receipt, "Address a task or its members. Forward granted references with share. queued means sent, receivedThrough confirms delivery."}
	askAction      = channelAction{`{action:"ask";message:string;share?:string[]}`, receipt, "Ask the parent for a decision only when blocked. A plain final answer delivers the result automatically."}
	shareAction    = channelAction{`{action:"share";task:number;message:string;share?:string[]}`, receipt, "Send needed evidence directly to a different assignment by its task number."}
)

func (r Role) actions() []channelAction {
	status := channelAction{args: `{action:"status";task?:number}`, result: "ToolResult<SwarmRoster>"}
	switch r {
	case Parent:
		status.help = "Task contacts and delivery receipts, keyed by task number."
		return []channelAction{status, instructAction}
	case Child:
		status.help = "Your task only, with batch task numbers when grouped."
		return []channelAction{status, askAction, shareAction}
	}
	return nil
}

func (r Role) writeChannel(out catalogWriter, form signatureFormat) {
	for _, a := range r.actions() {
		if form == qualifiedCall {
			out.WriteString("/** ")
			out.WriteString(a.help)
			out.WriteString(" */\n")
		}
		writeCall(out, "swarm", a.args, a.result, form)
	}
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
		return c(ctx, n, req)
	}
}
