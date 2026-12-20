// Purpose: Assemble the model-facing code tool and documented native function catalog.
// Pattern: Pure catalog projection.
// Usage: Agent requests expose this definition while the native catalog validates inner calls.
// Related: internal/tools/codemode/catalog_documentation.go, internal/tools/codemode/catalog_types.go, internal/tools/codemode/catalog_results.go.
package codemode

import (
	"strings"

	toolapi "github.com/keonho-kim/meca/internal/agent/tool"
	"github.com/keonho-kim/meca/internal/policy"
)

// Catalog describes the functions available to this model decision.
type Catalog struct {
	Shared bool
	Tools  []toolapi.Definition
}

// SizedDefinition reuses the exact byte count reserved by the caller.
func (c Catalog) SizedDefinition(size int64) toolapi.Definition {
	var description strings.Builder
	description.Grow(int(size))
	c.writeDefinition(&description)
	params := []toolapi.Parameter{{Name: "code", Description: "Self-contained async TypeScript function body. Define all locals here.", Kind: toolapi.Text, Required: true, MaxBytes: MaxCodeBytes}}
	return toolapi.Definition{Name: Name, Description: description.String(), Effect: policy.Command, Parameters: params}
}

func (c Catalog) writeDefinition(description catalogWriter) {
	tools := c.Tools
	description.WriteString(`Send one async TypeScript body. Strict TS7 checks before effects. QuickJS runs ES2022 with the declared host APIs. No imports, wrappers, fences or type suppression.
Await tools. Use one path per file call and Promise.all for independent work. Check status. Declare pages with let. If page.next_cursor, page = await page.next() advances without overlap. Return concise JSON with an explicit return or console.log. Variables are local to one script. Inspect partial effects before retrying.
For earlier facts copy the supplied history.read(...).content expression. Use it for file versions. The board lists shell and web results and shared notes. history.list().items and history.search(text).items are newest first. Entries: {title,author,tool,status?,task?,read()}. Extract with entry?.read().content. Your name is agent.name.
`)
	if c.Shared {
		description.WriteString("Share results via await history.post(title,body,notify?) or await entry.reply(body,notify?). Both return an entry. Filter lists by {author}. Notify a peer by name or a Swarm parent with 'parent'. Use entry.replies() for replies.\n")
	}
	description.WriteString(pageTypes)
	writeResultTypes(description, tools)
	description.WriteString("declare const tools: {\n")
	seen := map[string]bool{}
	for i := range tools {
		// The live team overview already covers routine roster and history reads.
		if tools[i].Native && (tools[i].Name == "list_team_members" || tools[i].Name == "read_team_messages") {
			continue
		}
		f := primary(&tools[i])
		if a := route(&tools[i]); a.Group != "" {
			if !seen[a.Group] {
				groupHelp(description, a.Group)
				seen[a.Group] = true
			}
			a.signature(description, tools[i])
			continue
		}
		writeEntry(description, tools[i], f, inlineHelp(tools[i]))
	}
	description.WriteString("};")
}

func writeEntry(description catalogWriter, tool toolapi.Definition, f binding, detailed bool) {
	if f.positional > 0 {
		writeFunctionHelp(description, f, tool.Parameters)
	} else {
		writeToolDocumentation(description, tool, detailed)
	}
	writeSignature(description, tool, f)
}

func optionalFields(fields []toolapi.Parameter) bool {
	for _, p := range fields {
		if p.Required {
			return false
		}
	}
	return true
}

func writeSignature(description catalogWriter, tool toolapi.Definition, f binding) {
	if a := route(&tool); a.Group != "" {
		a.signature(description, tool)
		return
	}
	if isIdentifier(f.name) {
		description.WriteString(f.name)
	} else {
		writeLiteral(description, f.name)
	}
	description.WriteString(": (")
	if f.positional > 0 {
		f.writeArgs(description, tool.Parameters)
	} else {
		description.WriteString("args")
		if tool.ArgumentType == "" && (len(tool.Parameters) == 0 || tool.Native && optionalFields(tool.Parameters)) {
			description.WriteByte('?')
		}
		description.WriteString(": ")
		if tool.Native && tool.ArgumentType != "" {
			description.WriteString(tool.ArgumentType)
		} else {
			writeObjectType(description, tool.Parameters)
		}
	}
	description.WriteString(")=>Promise<")
	if tool.Native && tool.ResultType != "" {
		writeReturnType(description, &tool)
	} else {
		description.WriteString("unknown")
	}
	description.WriteString(">;\n")
}

func writeResultTypes(out catalogWriter, tools []toolapi.Definition) {
	for _, tool := range tools {
		if tool.Native && tool.ResultDeclaration != "" {
			out.WriteString(tool.ResultDeclaration)
			return
		}
	}
}
