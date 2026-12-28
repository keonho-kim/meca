// Purpose: Serialize the active tool capabilities for one isolated worker.
// Pattern: Projection from the same native definitions TS7 checked.
// Usage: Program.Run passes only this request's bindings.
// Related: internal/tools/codemode/engine.go, internal/tools/codemode/bridge.go.
package codemode

import (
	"context"
	"runtime"
	"sync"

	toolapi "github.com/keonho-kim/meca/internal/agent/tool"
	"github.com/keonho-kim/meca/internal/tools/rtk"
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

func (b *Bindings) prepare() {
	b.once.Do(func() {
		b.types = declarations(b.catalog.Tools, b.catalog.Shared)
		b.entries = bindings(b.catalog.Tools)
	})
}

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

	Actions   []string          `json:",omitempty"`
	IDField   string            `json:",omitempty"`
	Operation string            `json:",omitempty"`
	Fields    map[string]string `json:",omitempty"`
}

func bindings(definitions []toolapi.Definition) []bindingEntry {
	exposed := make([]bindingEntry, 0, len(definitions))

	for i := range definitions {
		f := primary(&definitions[i])
		d := &definitions[i]
		a := route(d)
		item := bindingEntry{Continue: continuationFields(d), Name: f, Path: Reference(f), Actions: a.options(d), IDField: a.IDField}
		if d.Native {
			for _, p := range d.Parameters {
				if key := publicKey(p.Name); key != p.Name && p.Name != a.IDField && p.Name != "wait_seconds" && d.Name != "discuss" {
					if item.Fields == nil {
						item.Fields = make(map[string]string)
					}
					item.Fields[key] = p.Name
				}
			}
		}
		if d.Native && a.Group != "" {
			item.Operation = d.Name
		}
		exposed = append(exposed, item)
	}
	return exposed
}

func (b *Bindings) options(p Program) options {
	return options{b.entries, p.Channel != nil, b.catalog.Shared.hasHistory(), MaxResultBytes, MaxPending, maxConsoleBytes, rtk.MinBytes, runtime.GOOS, runtime.GOARCH, p.Directory, p.AgentName}
}
