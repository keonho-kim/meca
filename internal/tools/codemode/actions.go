// Purpose: Map one public action to one existing operation and its typed arguments.
// Pattern: Shared projection for the catalog, compiler, VM and call diagnostics.
// Usage: Native operations and app tools share the action selector. Apps own their nested arguments.
// Related: internal/tools/codemode/functions.go, internal/tools/codemode/runtime.go.
package codemode

import (
	"strings"

	"github.com/keonho-kim/meca/internal/agent/tool"
)

// action binds a public route to the request's selected contract.
type action struct {
	tool.Action
	*tool.Definition
}

func route(d *tool.Definition) action { return action{d.Action(), d} }

func (a action) hint() string {
	if a.Group == "app" {
		var out strings.Builder
		out.WriteString("tools.app({action:")
		writeLiteral(&out, a.Verb)
		out.WriteString(",args:{...}})")
		return out.String()
	}
	if a.Verb == "" {
		return Reference(a.Group) + "({action: ...})"
	}
	return Reference(a.Group) + `({action:"` + a.Verb + `", ...})`
}

var appResult = tool.ValueShape{Type: "Record<string,unknown>"}.Result()

func (a action) result() tool.ResultShape {
	d := a.Definition
	if !d.Native {
		return appResult
	}
	if d.Returns.Type == "" {
		return tool.ResultShape{Type: "unknown"}
	}
	return d.Returns
}

func (a action) arguments(out catalogWriter) {
	d := a.Definition
	switch {
	case !d.Native:
		out.WriteString(`{action:`)
		writeLiteral(out, d.Name)
		out.WriteString(";args")
		if optionalFields(d.Parameters) {
			out.WriteByte('?')
		}
		out.WriteByte(':')
		if len(d.Parameters) == 0 {
			out.WriteString("Record<string,never>")
		} else {
			writeFields(out, d.Parameters, false)
		}
		out.WriteByte('}')
	case a.Verb == "":
		if d.ArgumentType == "" {
			writeFields(out, d.Parameters, true)
		} else {
			out.WriteString(d.ArgumentType)
		}
	case d.ArgumentType != "":
		out.WriteString(`{action:"` + a.Verb + `"}&(` + d.ArgumentType + ")")
	default:
		out.WriteString(`{action:`)
		for i, option := range a.options() {
			if i != 0 {
				out.WriteByte('|')
			}
			writeLiteral(out, option)
		}
		for _, p := range d.Parameters {
			// The command bridge translates the public mode to service and
			// wait_seconds. Neither private switch is part of the script API.
			key := a.PublicField(p.Name)
			if key == "" {
				continue
			}
			if key == "mode" && a.Group == "command" {
				out.WriteString(`,mode?:"background"|"service"`)
				continue
			}
			out.WriteByte(',')
			out.WriteString(key)
			if !p.Required {
				out.WriteByte('?')
			}
			out.WriteByte(':')
			if p.Item != nil {
				out.WriteString("readonly " + p.Item.Name + "[]")
			} else {
				writeParameterType(out, p)
			}
		}
		out.WriteByte('}')
	}
}

func (a action) options() []string {
	d := a.Definition
	if a.Verb != "" {
		if d.Native && d.Name == "wait_command" {
			return []string{a.Verb, "status"}
		}
		return []string{a.Verb}
	}
	if a.Group != "web" {
		return nil
	}
	for _, p := range d.Parameters {
		if p.Name == "action" {
			return p.Values
		}
		if p.Name == "view" {
			return append(p.Values[:len(p.Values):len(p.Values)], tool.BrowserMore)
		}
	}
	return nil
}

func (a action) searchKeys() string {
	d := a.Definition
	if !d.Native {
		return d.Name + " "
	}
	if a.Group == "" {
		return ""
	}
	return d.Name + " " + strings.Join(a.options(), " ") + " "
}
