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
	Skills, MCP, Shared              bool
	Limit, Pending, Console          int
	Platform, Arch, Directory, Agent string
}
type bindingEntry struct {
	Name, Path string
	Native     bool `json:",omitempty"`
	Options    bool `json:",omitempty"`
	Continue   []string
	Keys       []string          `json:",omitempty"`
	Actions    []string          `json:",omitempty"`
	IDField    string            `json:",omitempty"`
	Operation  string            `json:",omitempty"`
	Fields     map[string]string `json:",omitempty"`
}

func (p Program) options(definitions []toolapi.Definition) options {
	exposed := make([]bindingEntry, 0, len(definitions))
	var skills, mcp bool

	for i := range definitions {
		f := primary(&definitions[i])
		d := &definitions[i]
		keys := make([]string, min(f.positional, len(d.Parameters)))
		for j := range keys {
			keys[j] = d.Parameters[j].Name
		}
		a := route(d)
		item := bindingEntry{Continue: continuationFields(d, f), Name: f.name, Path: Reference(f.name), Native: d.Native, Options: f.positional > 0 && len(d.Parameters) > f.positional, Keys: keys, Actions: a.options(d), IDField: a.IDField}
		if d.Native {
			for _, p := range d.Parameters[len(keys):] {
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
		if d.Native {
			skills = skills || d.Name == "search_skills"
			mcp = mcp || d.Name == "mcp"
		}
	}

	return options{exposed, skills, mcp, p.Channel != nil, MaxResultBytes, MaxPending, maxConsoleBytes, runtime.GOOS, runtime.GOARCH, p.Directory, p.AgentName}
}
