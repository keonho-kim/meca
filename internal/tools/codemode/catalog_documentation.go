// Purpose: Generate consistent summary and Args comments from each native tool contract.
// Pattern: Pure model-documentation projection.
// Usage: Definition documents every supplied local, MCP, team or external-app tool.
// Related: internal/tools/codemode/catalog.go, internal/tools/codemode/catalog_types.go, internal/agent/tool/schema.go.
package codemode

import (
	"strings"

	toolapi "github.com/keonho-kim/meca/internal/agent/tool"
)

// Native examples use the same public names and required fields as TS7.
// Shorthand arguments refer to variables supplied by the caller.
func writeExample(out catalogWriter, d *toolapi.Definition) {
	action := route(d)
	out.WriteString(resultBinding + "tools.")
	out.WriteString(action.Group)
	out.WriteString("({action:")
	writeLiteral(out, action.Verb)
	for _, p := range d.Parameters {
		if p.Required {
			out.WriteByte(',')
			out.WriteString(action.field(p.Name))
		}
	}
	out.WriteString("}); ")
}

func writeCommentLine(out catalogWriter, indent, text string) {
	for line := range strings.SplitSeq(text, "\n") {
		out.WriteString(" * ")
		out.WriteString(indent)
		out.WriteString(strings.ReplaceAll(line, "*/", `*\/`))
		out.WriteByte('\n')
	}
}

func writeToolDocumentation(out catalogWriter, tool toolapi.Definition, detailed bool) {
	out.WriteString("/** ")
	if !tool.Native || tool.ResultType != "never" {
		out.WriteString(resultBinding)
	} else {
		out.WriteString("await ")
	}
	parent := ""
	if tool.Native {
		out.WriteString(Reference(tool.Name))
		out.WriteString("(args)")
	} else {
		out.WriteString(strings.ReplaceAll(route(&tool).hint(), "*/", `*\/`))
		parent = "args"
	}
	if !detailed {
		out.WriteString(" — ")
		out.WriteString(summary(tool))
		out.WriteString(" */\n")
		return
	}
	out.WriteByte('\n')
	writeCommentLine(out, "", tool.Description)
	out.WriteString(" *\n * Args:\n")
	if len(tool.Parameters) == 0 {
		out.WriteString(" *   None.\n")
	}
	writeParameterDocumentation(out, tool.Parameters, parent, "  ", tool.Native && tool.Name == "mcp")
	out.WriteString(" */\n")
}

func writeParameterDocumentation(out catalogWriter, parameters []toolapi.Parameter, parent, indent string, mcp bool) {
	for _, p := range parameters {
		name := p.Name
		if parent != "" {
			name = parent + "." + name
		}
		presence := "optional"
		if mcp && name == "server" {
			presence = "required except for list"
		} else if p.Required {
			presence = "required"
		}
		if strings.ContainsAny(name, "\n*") || strings.ContainsAny(p.Description, "\n*") {
			writeCommentLine(out, indent, name+" ("+presence+"): "+p.Description)
		} else {
			out.WriteString(" * ")
			out.WriteString(indent)
			out.WriteString(name)
			out.WriteString(" (")
			out.WriteString(presence)
			out.WriteString("): ")
			out.WriteString(p.Description)
			out.WriteByte('\n')
		}
		if p.Kind == toolapi.ObjectList {
			writeParameterDocumentation(out, p.Fields, name+"[]", indent+"  ", false)
		}
	}
}
