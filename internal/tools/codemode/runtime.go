// Purpose: Expose immutable tool functions while keeping host bindings private.
// Pattern: JavaScript-to-JSON capability bridge.
// Usage: The serial driver drains pending promises outside JavaScript evaluation.
// Related: internal/tools/codemode/engine.go, internal/tools/codemode/contract.go.
package codemode

import (
	"context"
	"encoding/json"
	goruntime "runtime"
	"time"

	toolapi "github.com/keonho-kim/meca/internal/agent/tool"
	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	faults "github.com/keonho-kim/meca/internal/diagnostics/fault"
	"modernc.org/quickjs"
)

type runtime struct {
	agentName   string
	shared      bool
	tick        *quickjs.Value
	output      output
	directory   string
	ctx         context.Context
	vm          *quickjs.VM
	tools       *quickjs.Value
	deliver     *quickjs.Value
	isToolError *quickjs.Value
	serialize   *quickjs.Value
	pending     []Call
	active      map[int]bool
	calls       int
	defs        []toolapi.Definition
	remaining   time.Duration
}

func (r *runtime) close() {
	for _, value := range []*quickjs.Value{r.tick, r.serialize, r.deliver, r.isToolError, r.tools} {
		if value != nil {
			value.Free()
		}
	}
}

func (r *runtime) install(definitions []toolapi.Definition) error {
	type entry struct {
		Name, Path string
		Native     bool `json:",omitempty"`
		Options    bool `json:",omitempty"`
		Continue   []string
		Keys       []string `json:",omitempty"`
		Actions    []string `json:",omitempty"`
		IDField    string   `json:",omitempty"`
		Operation  string   `json:",omitempty"`
	}
	exposed := make([]entry, 0, len(definitions))
	var skills, mcp bool
	r.defs = definitions
	r.active = make(map[int]bool)
	for i := range definitions {
		f := primary(&definitions[i])
		d := &definitions[i]
		keys := make([]string, min(f.positional, len(d.Parameters)))
		for j := range keys {
			keys[j] = d.Parameters[j].Name
		}
		a := route(d)
		item := entry{Continue: continuationFields(d, f), Name: f.name, Path: Reference(f.name), Native: d.Native, Options: f.positional > 0 && len(d.Parameters) > f.positional, Keys: keys, Actions: a.options(d), IDField: a.IDField}
		if a.Group != "" {
			item.Operation = d.Name
		}
		exposed = append(exposed, item)
		if d.Native {
			skills = skills || d.Name == "search_skills"
			mcp = mcp || d.Name == "mcp"
		}
	}
	if err := r.vm.RegisterHostFunc("__mecaOutput", r.output.write); err != nil {
		return runtimeError(err)
	}
	if err := r.vm.RegisterHostFunc("__mecaLookup", lookup(definitions, r.shared)); err != nil {
		return runtimeError(err)
	}
	if err := r.vm.RegisterHostFunc("__mecaCall", r.enqueue); err != nil {
		return runtimeError(err)
	}
	encoded, err := json.Marshal(exposed)
	if err != nil {
		return runtimeError(err)
	}
	return r.step(func() error {
		factory, err := bridgeFactory(r.vm)
		if err != nil {
			return err
		}
		defer factory.Free()
		controller, err := factory.CallValue(quickjs.UndefinedValue, string(encoded), skills, mcp, MaxResultBytes, MaxPending, maxConsoleBytes, goruntime.GOOS, goruntime.GOARCH, r.directory, r.agentName)
		if err != nil {
			return err
		}
		defer controller.Free()
		for _, binding := range []struct {
			name   string
			target **quickjs.Value
		}{{"tick", &r.tick}, {"tools", &r.tools}, {"deliver", &r.deliver}, {"isToolError", &r.isToolError}, {"serialize", &r.serialize}} {
			atom, err := r.vm.NewAtom(binding.name)
			if err != nil {
				return err
			}
			value, err := controller.GetPropertyValue(atom)
			if err != nil {
				return err
			}
			*binding.target = &value
		}
		return nil
	})
}

func (r *runtime) enqueue(args []any) (any, error) {
	if err := r.ctx.Err(); err != nil {
		return nil, err
	}
	if len(args) != 2 {
		return nil, faults.New(diag.InvalidArgument, diag.CodeInvalidBridge)
	}
	index, ok := args[0].(int)
	body, bodyOK := args[1].(string)
	if !ok || index < 0 || index >= len(r.defs) || !bodyOK || len(body) == 0 || body[0] != '{' || len(body) > MaxArgumentBytes {
		return nil, faults.New(diag.InvalidArgument, diag.CodeInvalidBridge)
	}
	if r.calls >= MaxCalls || len(r.active) >= MaxPending {
		return nil, faults.New(diag.ResourceExhausted, diag.CodeResourceLimit, "tool calls")
	}
	arguments := json.RawMessage(body)
	if !json.Valid(arguments) {
		return nil, faults.New(diag.InvalidArgument, diag.CodeInvalidBridge)
	}
	r.calls++
	r.active[r.calls] = true
	r.pending = append(r.pending, Call{ID: r.calls, Name: r.defs[index].Name, Arguments: arguments})
	return r.calls, nil
}
