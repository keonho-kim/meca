// Purpose: Generate consistent summary and Args comments from each native tool contract.
// Pattern: Pure model-documentation projection.
// Usage: Definition documents every supplied local, MCP, team or external-app tool.
// Related: internal/tools/codemode/catalog.go, internal/tools/codemode/catalog_types.go, internal/agent/tool/schema.go.
package codemode

import (
	"strings"

	toolapi "github.com/keonho-kim/meca/internal/agent/tool"
)

func writeCommentLine(out catalogWriter, indent, text string) {
	for line := range strings.SplitSeq(text, "\n") {
		out.WriteString(" * ")
		out.WriteString(indent)
		out.WriteString(strings.ReplaceAll(line, "*/", `*\/`))
		out.WriteByte('\n')
	}
}

func writeToolDocumentation(out catalogWriter, tool toolapi.Definition, detailed bool) {
	if tool.Native && tool.Name == "wait_command" {
		out.WriteString("/** " + tool.Description + " */\n")
		return
	}
	out.WriteString("/** ")
	if tool.ResultType != "never" {
		out.WriteString(resultBinding)
	} else {
		out.WriteString("await ")
	}
	a := route(&tool)
	if a.Group != "" {
		out.WriteString(Reference(a.Group))
		if a.Verb == "" {
			out.WriteString("(args)")
		} else {
			out.WriteString(`({action:"` + a.Verb + `", ...args})`)
		}
	} else if tool.Native && tool.Name == toolapi.WebFetch {
		out.WriteString("tools.web_fetch(url)")
	} else {
		out.WriteString(Reference(tool.Name))
		out.WriteString("(args)")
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
	fields := tool.Parameters
	if tool.Native {
		fields = append([]toolapi.Parameter(nil), fields...)
		for i, p := range fields {
			fields[i].Name = a.field(p.Name)
			if tool.Name == toolapi.BrowserInspect && p.Name == "view" {
				fields[i].Name = "action"
				fields[i].Values = append(p.Values[:len(p.Values):len(p.Values)], "more")
				fields[i].Required = true
			}
		}
	}
	writeParameterDocumentation(out, fields, "", "  ", tool.Native && tool.Name == "mcp")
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
