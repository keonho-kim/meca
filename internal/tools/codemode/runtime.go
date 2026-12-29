// Purpose: Serialize the active tool capabilities for one isolated worker.
// Pattern: Projection from the same native definitions TS7 checked.
// Usage: Program.Run passes only this request's bindings.
// Related: internal/tools/codemode/engine.go, internal/tools/codemode/bridge.go.
package codemode

import (
	"context"
	"sync"

	toolapi "github.com/keonho-kim/meca/internal/agent/tool"
)

type operation struct {
	ID, Index          int
	Kind, Body, Action string
	Args               []any
	Continuation       bool
}
type turn struct {
	Calls                                         []operation
	Output                                        [][]any
	Done, Failed, Rejected, Unresolved, Unawaited bool
	Kind, Error, Stack                            string
	Value                                         *string
}
type response struct {
	ID    int    `json:"id"`
	Value any    `json:"value"`
	Error string `json:"error,omitempty"`
	Tool  bool   `json:"tool,omitempty"`
}

// Bindings keeps the compiler and worker projections of one immutable tool
// selection together. It never captures a program, worker, directory or agent.
type Bindings struct {
	catalog Catalog
	once    sync.Once
	types   string
	entries []bindingEntry
}

// Bind is lazy. Callers replace the binding when capabilities or roles change.
func (c Catalog) Bind() *Bindings { return &Bindings{catalog: c.scoped()} }

// Run uses a one-call selection for dynamic capabilities such as Swarm controls.
func (p Program) Run(ctx context.Context, defs []toolapi.Definition, dispatch Dispatch) (Result, error) {
	return Catalog{Tools: defs, Shared: p.Role}.Bind().Run(ctx, p, dispatch)
}

type options struct {
	Bindings                         []bindingEntry
	Shared, History                  bool
	Limit, Pending, Console, Preview int
	Platform, Arch, Directory, Agent string
}
type bindingEntry struct {
	Name, Path string

	Continue []string

	Actions   []string     `json:",omitempty"`
	Operation string       `json:",omitempty"`
	Fields    []fieldAlias `json:",omitempty"`
}

// A rename can apply to a single parameter or each record of an object list.
type fieldAlias struct {
	Key, Name string
	List      string `json:",omitempty"`
}

func (item *bindingEntry) aliases(a action, params []toolapi.Parameter, list string) {
	for i := range params {
		p := &params[i]
		key := a.PublicField(p.Name)
		// The discriminator and command mode select behavior, not just names.
		if key != "" && key != p.Name && key != "action" && key != "mode" {
			item.Fields = append(item.Fields, fieldAlias{Key: key, Name: p.Name, List: list})
		}
		if p.Kind == toolapi.ObjectList && list == "" {
			item.aliases(a, p.Fields, p.Name)
		}
	}
}

func bindings(definitions []toolapi.Definition) []bindingEntry {
	exposed := make([]bindingEntry, 0, len(definitions))

	for i := range definitions {
		d := &definitions[i]
		a := route(d)
		f := a.name()
		item := bindingEntry{Continue: continuationFields(d), Name: f, Path: Reference(f), Actions: a.options()}
		if d.Native {
			item.aliases(a, d.Parameters, "")
		}
		if d.Native && a.Group != "" {
			item.Operation = d.Name
		}
		exposed = append(exposed, item)
	}
	return exposed
}
