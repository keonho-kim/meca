// Purpose: Serialize the active tool capabilities for one isolated worker.
// Pattern: Projection from the same native definitions TS7 checked.
// Usage: Program.Run passes only this request's bindings.
// Related: internal/tools/codemode/engine.go, internal/tools/codemode/bridge.go.
package codemode

import (
	"runtime"

	toolapi "github.com/keonho-kim/meca/internal/agent/tool"
)

type options struct {
	Bindings                         []bindingEntry
	Shared                           bool
	Limit, Pending, Console          int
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

func (p Program) options(definitions []toolapi.Definition) options {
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
		if a.Group != "" {
			item.Operation = d.Name
		}
		exposed = append(exposed, item)
	}
	return options{exposed, p.Channel != nil, MaxResultBytes, MaxPending, maxConsoleBytes, runtime.GOOS, runtime.GOARCH, p.Directory, p.AgentName}
}
