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
	"read_file":        {"read", "Missing files return status=\"missing\". Read value.text when status=\"ok\". Lines start at 1.", 1},
	"list_directory":   {"list", "List one directory (default root). Use value.entries or iterate the result.", 1},
	"write_file":       {"write", "Write complete UTF-8 text as supplied, creating missing parents.", 2},
	"edit_file":        {"edit", "Replace one exact match from the read value.text. Empty newText deletes it.", 3},
	"create_directory": {"mkdir", "Create a directory and missing parents.", 1},
	"execute_command":  {"shell", "Check value.exitCode, value.stdout and value.stderr. Use {service:true} for a temporary server without workspace writes, {background:true} for finite background work.", 1},
}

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

func (f binding) writeArgs(out catalogWriter, params []tool.Parameter) {
	if f.name == "shell" {
		out.WriteString("command:string, options?:{stdin?:string; background?:boolean; service?:boolean}")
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
		writeFields(out, params[n:], true)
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
	out.WriteString("/** " + resultBinding)
	out.WriteString(Reference(f.name))
	out.WriteString("(")
	for i, p := range params[:min(len(params), f.positional)] {
		if !p.Required {
			break
		}
		if i != 0 {
			out.WriteString(", ")
		}
		out.WriteString(publicKey(p.Name))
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
		if d.Native {
			issue.Field = a.field(issue.Field)
		}
		issue.Field = prefix + issue.Field
	}
}

// Exposes reports whether a native operation already owns an app tool name.
func Exposes(d tool.Definition, name string) bool {
	return primary(&d).name == name
}
