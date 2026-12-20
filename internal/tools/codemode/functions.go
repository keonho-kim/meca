// Purpose: Define positional calls over the current local workspace tools.
// Pattern: Model-facing signature projection.
// Usage: The VM, catalog and TypeScript declarations share these bindings.
// Related: internal/tools/codemode/bridge.go, internal/tools/codemode/compile.go.
package codemode

import (
	"strings"

	"github.com/keonho-kim/meca/internal/agent/tool"
)

// Only public aliases and the positional boundary are specific to Code Mode.
// The host schema supplies the names, types, optionality and option fields.
type binding struct {
	name, help string
	positional int
}

var workspace = map[string]binding{
	"read_file":        {"read", "Missing files return status=\"missing\". Read content when status=\"ok\". Lines start at 1.", 1},
	"list_directory":   {"list", "List one directory (default root, 100 entries). Missing directories return status=\"missing\".", 1},
	"write_file":       {"write", "Write complete UTF-8 text as supplied, creating missing parents.", 2},
	"edit_file":        {"edit", "Replace one exact match from (await tools.read(path)).content. Empty newText deletes it.", 3},
	"create_directory": {"mkdir", "Create a directory and missing parents.", 1},
	"execute_command":  {"shell", "POSIX shell. Use {background:true} for services. Check exit_code even on success.", 1},
}

func publicKey(key string) string {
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

func (f binding) writeArgs(out catalogWriter, params []tool.Parameter) {
	if f.name == "shell" {
		out.WriteString("command:string, options?:{stdin?:string; background?:boolean}")
		return
	}
	n := min(f.positional, len(params))
	for i, p := range params[:n] {
		if i > 0 {
			out.WriteString(", ")
		}
		out.WriteString(publicKey(p.Name))
		if !p.Required {
			out.WriteByte('?')
		}
		out.WriteByte(':')
		writeParameterType(out, p)
	}
	if n < len(params) {
		out.WriteString(", options?:")
		writeObjectType(out, params[n:])
	}
}

// PublicName uses the same operation aliases as the script bindings.
func PublicName(name string) string {
	return primary(&tool.Definition{Name: name, Native: true}).name
}

func primary(d *tool.Definition) binding {
	if a := route(d); a.Group != "" {
		return binding{name: a.Group}
	}
	if d.Native {
		if f, ok := workspace[d.Name]; ok {
			return f
		}
	}
	return binding{name: d.Name}
}

func writeFunctionHelp(out catalogWriter, f binding, params []tool.Parameter) {
	out.WriteString("/** await ")
	out.WriteString(Reference(f.name))
	out.WriteString("(")
	for i, p := range params[:min(len(params), f.positional)] {
		if i != 0 {
			out.WriteString(", ")
		}
		out.WriteString(publicKey(p.Name))
		if !p.Required {
			out.WriteString("?")
		}
	}
	if len(params) > f.positional {
		out.WriteString(", options?")
	}
	out.WriteString(") — ")
	out.WriteString(f.help)
	out.WriteString(" */\n")
}

// CallHint corrects bare names and internal host names without making them callable.
func CallHint(defs []tool.Definition, name string) string {
	for i := range defs {
		f := primary(&defs[i])
		if name == f.name || name == defs[i].Name {
			if a := route(&defs[i]); a.Group != "" {
				if a.Group == name {
					return Reference(name) + "({action: ...})"
				}
				return a.hint()
			}
			if f.positional == 0 {
				return Reference(f.name) + "({...})"
			}
			var out strings.Builder
			f.writeArgs(&out, defs[i].Parameters)
			return Reference(f.name) + "(" + out.String() + ")"
		}
	}
	return ""
}

// DescribeArguments identifies the public function rather than the internal operation.
func DescribeArguments(d *tool.Definition, invalid *tool.ArgumentError) {
	f := primary(d)
	a := route(d)
	prefix := Reference(f.name) + "(...) "
	if a.Group != "" {
		prefix = a.hint() + " "
	}
	for i := range invalid.Issues {
		issue := &invalid.Issues[i]
		for _, p := range d.Parameters[:min(len(d.Parameters), f.positional)] {
			if issue.Field == p.Name {
				issue.Field = publicKey(p.Name)
				break
			}
		}
		issue.Field = prefix + a.field(issue.Field)
	}
}

// Exposes reports whether a native operation already owns an app tool name.
func Exposes(d tool.Definition, name string) bool {
	return primary(&d).name == name
}
