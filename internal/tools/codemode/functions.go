// Purpose: Project public tool names and field diagnostics from action routes.
// Pattern: Model-facing signature projection.
// Usage: The VM, catalog and TypeScript declarations share these bindings.
// Related: internal/tools/codemode/bridge.go, internal/tools/codemode/compile.go.
package codemode

import (
	"strings"

	"github.com/keonho-kim/meca/internal/agent/tool"
)

func publicKey(key string) string {
	if key == "member_name" {
		return "name"
	}
	if !strings.Contains(key, "_") {
		return key
	}
	parts := strings.Split(key, "_")
	for i := 1; i < len(parts); i++ {
		if len(parts[i]) > 0 {
			parts[i] = strings.ToUpper(parts[i][:1]) + parts[i][1:]
		}
	}
	return strings.Join(parts, "")
}

// Operation identifies the callable and discriminator separately in observations.
func Operation(d *tool.Definition) (string, string) {
	if a := route(d); a.Group != "" {
		return a.Group, a.Verb
	}
	return d.Name, ""
}

func primary(d *tool.Definition) string {
	if group := route(d).Group; group != "" {
		return group
	}
	return d.Name
}

// Board journals use compact kind names. Resolve both directions from
// the same operation map, without altering stored events.
var boardLabels = map[string]string{"shell": "execute_command", "read": "read_file"}

func HistoryOperation(name string, shared bool) (string, string) {
	if shared && boardLabels[name] != "" {
		name = boardLabels[name]
	}
	return Operation(&tool.Definition{Name: name, Native: true})
}

func HistoryOperations(query string, shared bool) []string {
	if query == "" {
		return nil
	}
	term := strings.ToLower(query)
	var matches []string
	for name, a := range actions {
		if strings.Contains(a.Group+"."+a.Verb, term) {
			if shared {
				for label, op := range boardLabels {
					if op == name {
						name = label
						break
					}
				}
			}
			matches = append(matches, name)
		}
	}
	return matches
}

// CallHint corrects bare names and internal host names without making them callable.
func CallHint(defs []tool.Definition, name string) string {
	switch name {
	case "catalog", "search":
		return `tools.catalog({action:"search"})`
	case "describe":
		return `tools.catalog({action:"describe",path})`
	case "history":
		return `tools.history({action:"list"})`
	}
	for i := range defs {
		f := primary(&defs[i])
		if name == f || name == defs[i].Name {
			if a := route(&defs[i]); a.Group != "" {
				if a.Group == name {
					return Reference(name) + "({action: ...})"
				}
				return a.hint()
			}
			return Reference(f) + "({...})"
		}
	}
	return ""
}

// DescribeArguments identifies the public function rather than the internal operation.
func DescribeArguments(d *tool.Definition, invalid *tool.ArgumentError) {
	f := primary(d)
	a := route(d)
	prefix := Reference(f) + "(...) "
	if a.Group != "" {
		prefix = a.hint() + " "
	}
	for i := range invalid.Issues {
		issue := &invalid.Issues[i]
		if d.Native {
			issue.Field = a.field(issue.Field)
		} else {
			issue.Field = "args." + issue.Field
		}
		issue.Field = prefix + issue.Field
	}
}

// Exposes reports whether a native operation already owns an app tool name.
func Exposes(d tool.Definition, name string) bool {
	return primary(&d) == name
}
