// Purpose: Freeze app-owned tool plans and execute only their bound preparation references.
// Pattern: External effect adapter.
// Usage: Request routing exposes these definitions inside the existing Code Mode catalog.
// Related: internal/host, internal/agent/run/prepare_execution.go, internal/tools/routing.
package external

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sync/atomic"
	"time"

	tool "github.com/keonho-kim/meca/internal/agent/tool"
	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	"github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/host"
	"github.com/keonho-kim/meca/internal/policy"
	"github.com/keonho-kim/meca/internal/provider/connection"
)

type Executor struct {
	Host        *host.Registry
	Connection  string
	Context     host.Context
	definitions []tool.Definition
}
type PrepareRequest struct {
	Call    host.NativeCall
	Scope   policy.Scope
	Context host.Context
	Binding string
}
type Prepared struct {
	Ref, Binding, Revision string
	Preparation            tool.Preparation
}
type ExecuteRequest struct {
	Prepared Prepared
	Call     host.NativeCall
}
type Executed struct {
	Ref, Binding string
	Result       host.ToolResult
}
type operation struct {
	executor *Executor
	call     tool.Call
	prepared Prepared
	executed atomic.Bool
	released atomic.Bool
}

func New(r *host.Registry, context host.Context) (*Executor, error) {
	if r == nil {
		return nil, fault.New(diag.Unavailable, diag.HostUnavailable)
	}
	c, v := r.Catalog()
	if c.ID == "" || c.App != context.App || c.Version != context.ToolVersion {
		return nil, fault.New(diag.Unavailable, diag.HostUnavailable)
	}
	return &Executor{Host: r, Connection: c.ID, Context: context, definitions: v.Tools}, nil
}
func (e *Executor) Definitions() []tool.Definition {
	return tool.AppendDefinitions(nil, e.definitions)
}
func (e *Executor) Owns(name string) bool {
	for _, d := range e.definitions {
		if d.Name == name {
			return true
		}
	}
	return false
}
func (e *Executor) Prepare(ctx context.Context, scope policy.Scope, call tool.Call) (tool.Execution, error) {
	if err := scope.Check(); err != nil {
		return nil, err
	}
	var definition *tool.Definition
	for i := range e.definitions {
		if e.definitions[i].Name == call.Name {
			definition = &e.definitions[i]
			break
		}
	}
	if definition == nil {
		return nil, fault.New(diag.InvalidArgument, diag.HostInvalid, "unknown external tool")
	}
	if err := call.Check(); err != nil {
		return nil, err
	}
	if _, err := tool.ValidateArguments(*definition, call.Arguments); err != nil {
		return nil, err
	}
	call.Arguments = append(json.RawMessage(nil), call.Arguments...)
	native := host.EncodeCall(call)
	body, _ := json.Marshal(struct {
		Call       host.NativeCall
		Context    host.Context
		Connection string
	}{native, e.Context, e.Connection})
	hash := sha256.Sum256(body)
	binding := hex.EncodeToString(hash[:])
	var p Prepared
	retained := false
	defer func() {
		if !retained && connection.ValidExternalID(p.Ref) {
			e.Host.Notify(e.Connection, "release", p.Ref)
		}
	}()
	if err := e.Host.Invoke(ctx, e.Connection, "tool.prepare", PrepareRequest{native, scope, e.Context, binding}, &p); err != nil {
		return nil, err
	}
	if !connection.ValidExternalID(p.Ref) || p.Binding != binding || !connection.ValidExternalID(p.Revision) || !connection.ValidExternalID(p.Preparation.Target) {
		return nil, fault.New(diag.InvalidArgument, diag.HostInvalid, "prepared tool binding")
	}
	p.Preparation.Name = call.Name
	retained = true
	return &operation{executor: e, call: call, prepared: p}, nil
}
func (op *operation) Preparation() tool.Preparation { return op.prepared.Preparation }
func (op *operation) Release() {
	if op.released.CompareAndSwap(false, true) {
		op.executor.Host.Notify(op.executor.Connection, "release", op.prepared.Ref)
	}
}
func (op *operation) Execute(ctx context.Context) (tool.Result, error) {
	if err := ctx.Err(); err != nil {
		return tool.Result{StartedKnown: true}, err
	}
	if op.released.Load() || !op.executed.CompareAndSwap(false, true) {
		return tool.Result{StartedKnown: true}, fault.New(diag.Conflict, diag.HostConflict)
	}
	defer op.Release()
	e := op.executor
	release, err := e.Host.AcquireEffect(ctx)
	if err != nil {
		return tool.Result{StartedKnown: true}, err
	}
	defer release()
	body, _ := json.Marshal(ExecuteRequest{op.prepared, host.EncodeCall(op.call)})
	call, err := e.Host.Begin(ctx, e.Connection, "tool.execute", body)
	if err != nil {
		return tool.Result{StartedKnown: true}, err
	}
	defer call.Release()
	response, err := call.Next(ctx)
	if err != nil && (ctx.Err() != nil || fault.Code(err) == diag.Unavailable) {
		e.Host.Notify(e.Connection, "cancel", call.ID)
		cleanup, stop := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		response, err = call.Next(cleanup)
		stop()
	}
	unknown := tool.Result{Started: true, Failed: true}
	if err != nil {
		return unknown, err
	}
	if response.Kind == "failed" {
		return unknown, host.RemoteError(response.Payload)
	}
	if response.Kind != "done" {
		return unknown, fault.New(diag.InvalidArgument, diag.HostInvalid, "tool completion")
	}
	var result Executed
	if err := host.Decode(response.Payload, &result); err != nil {
		return unknown, err
	}
	if result.Ref != op.prepared.Ref || result.Binding != op.prepared.Binding {
		return unknown, fault.New(diag.Conflict, diag.HostConflict)
	}
	native := result.Result.Native()
	if native.Process != nil {
		return unknown, fault.New(diag.InvalidArgument, diag.HostInvalid, "app services must use content handles")
	}
	if !json.Valid(native.Content) || len(native.Content) > 8<<20 {
		return unknown, fault.New(diag.InvalidArgument, diag.HostInvalid, "tool result")
	}
	for _, image := range native.Images {
		if image.Digest != fmt.Sprintf("%x", sha256.Sum256(image.Data)) {
			return unknown, fault.New(diag.InvalidArgument, diag.HostInvalid, "image digest")
		}
		if err := image.Check(); err != nil {
			return unknown, err
		}
	}
	return native, nil
}
