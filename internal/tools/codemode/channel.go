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
	TeamChild
)
const roster = `Record<number,{state:string;mode:"single"|"team";members:string[];activity?:string;progress?:string;receivedThrough?:Record<string,string>}>`
const receipt = `ToolResult<{ref?:string;count:number;current?:` + roster + `},"queued"|"unavailable">`

type channelAction struct{ args, result, help string }

var (
	statusAction   = channelAction{`{action:"status";task?:number}`, "ToolResult<" + roster + ">", "Omit task for active assignments as parent, or your own assignment as child. Only parents can inspect other tasks."}
	instructAction = channelAction{`{action:"instruct";message:string;share?:string[]}&({task:number;to?:never}|{to:string|string[];task?:never})`, receipt, "Update active work by task or agent. Grant shell or report refs with share. queued means sent. Check receivedThrough for receipt."}
	reportAction   = channelAction{`{action:"report";message:string;share?:string[]}&({task:number;decision?:never}|{task?:never;decision?:boolean})`, receipt, "Share own shell and report refs via share. Intermediate evidence only. Target a sibling task or omit task for the parent. Use decision:true for blockers. Return final results in your answer."}
)

func (r Role) actions() []channelAction {
	switch r {
	case Parent:
		return []channelAction{statusAction, instructAction}
	case Child:
		return []channelAction{statusAction, reportAction}
	case TeamChild:
		return []channelAction{reportAction}
	}
	return nil
}

func (r Role) types() string {
	var out strings.Builder
	for _, a := range r.actions() {
		out.WriteString("/** " + a.help + " */\nswarm(args:" + a.args + "):Promise<" + a.result + ">;\n")
	}
	return out.String()
}

type Channel func(context.Context, int, Request) (any, error)
type Request struct {
	Share    []string        `json:"share,omitempty"`
	Action   string          `json:"action"`
	To       json.RawMessage `json:"to"`
	Message  string          `json:"message"`
	Task     int             `json:"task"`
	Decision bool            `json:"decision,omitempty"`
	Targets  []string        `json:"-"`
}

func (r *Request) valid(raw string, role Role) bool {
	dec := json.NewDecoder(bytes.NewBufferString(raw))
	dec.DisallowUnknownFields()
	if dec.Decode(r) != nil || r.Decision && r.Action != "report" {
		return false
	}
	if (role == Child || role == Parent) && r.Action == "status" {
		return r.Share == nil && r.Task >= 0 && r.To == nil && r.Message == ""
	}
	if role == Child || role == TeamChild {
		if r.Action != "report" || r.Task < 0 || r.To != nil || strings.TrimSpace(r.Message) == "" || r.Task > 0 && r.Decision {
			return false
		}
		r.Targets = []string{"parent"}
		if r.Task > 0 {
			r.Targets = []string{strconv.Itoa(r.Task)}
		}
		return true
	}
	if role != Parent {
		return false
	}
	if r.Action != "instruct" || strings.TrimSpace(r.Message) == "" {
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
