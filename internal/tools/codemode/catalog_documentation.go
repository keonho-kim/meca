// Purpose: Generate consistent summary and Args comments from each native tool contract.
// Pattern: Pure model-documentation projection.
// Usage: Definition documents every supplied local, MCP, team or external-app tool.
// Related: internal/tools/codemode/catalog.go, internal/tools/codemode/catalog_types.go, internal/agent/tool/schema.go.
package codemode

import (
	"strings"

	toolapi "github.com/keonho-kim/meca/internal/agent/tool"
)

// Keep the initial index small. The action owns both the short guidance
// and the extra information available in discovery.
func (a action) writeHelp(out catalogWriter, detail bool) {
	d := a.Definition
	if d.Native {
		if d.Description != "" || d.Example != "" {
			out.WriteString("/** ")
			if d.Example != "" {
				out.WriteString(commentText(d.Example))
				out.WriteByte(' ')
			}
			out.WriteString(commentText(d.Description))
			out.WriteString(" */\n")
		}
		if !detail {
			return
		}
		if d.Detail != "" {
			out.WriteString("/** ")
			out.WriteString(commentText(d.Detail))
			out.WriteString(" */\n")
		}
		// The public signature already expresses optional and conditional
		// fields. Only document arguments that have additional guidance.
		a.writeParameterHelp(out, d.Parameters, "")
		return
	}
	out.WriteString("/** ")
	out.WriteString(commentText(a.hint()))
	if !detail && (len(d.Description) > 256 || len(d.Parameters) > 4) {
		out.WriteString(" ")
		out.WriteString(summary(*d))
		out.WriteString(" */\n")
		return
	}
	out.WriteByte('\n')
	for line := range strings.SplitSeq(d.Description, "\n") {
		out.WriteString(" * ")
		out.WriteString(commentText(line))
		out.WriteByte('\n')
	}
	out.WriteString(" */\n")
	a.writeParameterHelp(out, d.Parameters, "args.")
}

func commentText(s string) string { return strings.ReplaceAll(s, "*/", `*\/`) }

func (a action) writeParameterHelp(out catalogWriter, params []toolapi.Parameter, prefix string) {
	for i := range params {
		p := &params[i]
		name := a.PublicField(p.Name)
		if name == "" {
			continue
		}
		if p.Description != "" {
			out.WriteString("/** ")
			out.WriteString(commentText(prefix))
			out.WriteString(commentText(name))
			out.WriteString(": ")
			out.WriteString(commentText(p.Description))
			out.WriteString(" */\n")
		}
		if p.Kind == toolapi.ObjectList {
			a.writeParameterHelp(out, p.Fields, prefix+name+"[].")
		}
	}
}
