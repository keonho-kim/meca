// Purpose: Assemble the model-facing code tool and documented native function catalog.
// Pattern: Pure catalog projection.
// Usage: Agent requests expose this definition while the native catalog validates inner calls.
// Related: internal/tools/codemode/catalog_documentation.go, internal/tools/codemode/catalog_types.go, internal/tools/local/catalog/results.go.
package codemode

import (
	"slices"
	"strings"

	toolapi "github.com/keonho-kim/meca/internal/agent/tool"
	"github.com/keonho-kim/meca/internal/policy"
)

// Catalog describes the functions available to this model decision.
type Catalog struct {
	Shared Role
	Tools  []toolapi.Definition
}

// Filter once at each public entry point. A broader caller-supplied catalog
// cannot widen the parent dispatcher, discovery results or TypeScript surface.
func (c Catalog) scoped() Catalog {
	if c.Shared == Parent {
		hidden := func(d toolapi.Definition) bool { return route(&d).Group != "swarm" }
		if slices.ContainsFunc(c.Tools, hidden) {
			c.Tools = slices.DeleteFunc(slices.Clone(c.Tools), hidden)
		}
	}
	return c
}

const resultBinding = "const {status, value} = await "

// This contract applies at every phase, including the first delegation.
const executionContract = `One async TypeScript body per response. Only listed tools and input fields. No imports or direct I/O.
Destructure {status,value} after await. Check status. Batch independent calls with Promise.all. Use return for computed results.
`

// SizedDefinition reuses the exact byte count reserved by the caller.
func (c Catalog) SizedDefinition(size int64) toolapi.Definition {
	var description strings.Builder
	description.Grow(int(size))
	c.writeDefinition(&description)
	params := []toolapi.Parameter{{Name: "code", Description: "Self-contained async TypeScript function body. Define all locals here.", Kind: toolapi.Text, Required: true, MaxBytes: MaxCodeBytes}}
	return toolapi.Definition{Name: Name, Description: description.String(), Effect: policy.Command, Parameters: params}
}

func (c Catalog) writeDefinition(description catalogWriter) {
	c = c.scoped()
	tools := c.Tools
	description.WriteString(executionContract)
	if c.Shared == Parent {
		description.WriteString("Complete coordinator API below. Only delegated workers have workspace access.\n")
		writeSurface(description, tools, c.Shared, "")
		return
	}
	description.WriteString(`Compute on original values in the script. Complete sequences and columns preserve all rows in order. Ranges {from..to..step} advance together. Truncated previews can omit details.
`)
	if c.Shared == Child && canIndexActions(tools) {
		c.writeWorkerIndex(description)
		return
	}
	description.WriteString(`TS7 checks ES2023. No type suppression. Pages support for await and value.nextCursor. Use agent.name for identity.
Full types via tools.catalog describe ("runtime" for APIs).
`)
	writeSurface(description, tools, c.Shared, "")
}

// The model and exact lookup must show the same active capabilities.
func writeSurface(out catalogWriter, tools []toolapi.Definition, shared Role, only string) {
	// Keep detailed output declarations off the default path when a
	// shorter projection already names the accessible properties.
	if only == "history" {
		out.WriteString(shared.resultTypes())
	} else {
		out.WriteString(resultTypes)
		if shared.hasHistory() {
			out.WriteString(pageTypes)
		}
	}
	writeDeclarations(out, tools, only, only == "")
	if only == "" || only == "swarm" {
		out.WriteString(shared.declarations())
	}
	if only == "catalog" {
		out.WriteString("type SearchKey = `tools.${string}`;\n")
	}
	writeFunctions(out, tools, only, false)
	if only == "" || only == "swarm" {
		shared.writeChannel(out, qualifiedCall)
	}
	writeLookups(out, shared, only, qualifiedCall)
}

func writeFunctions(out catalogWriter, tools []toolapi.Definition, only string, inputsOnly bool) {
	var seen []string
	for i := range tools {
		d := &tools[i]
		name := primary(d)
		if only != "" && only != name {
			continue
		}
		if route(d).Group != "" {
			if slices.Contains(seen, name) {
				continue
			}
			seen = append(seen, name)
			groupHelp(out, name, tools)
			// Keep overloads adjacent even when the runtime registers them in
			// a different order. Each app action documents its own fields.
			for j := i; j < len(tools); j++ {
				member := &tools[j]
				if route(member).Group != name {
					continue
				}
				if !member.Native {
					writeToolDocumentation(out, *member, only != "" || inlineHelp(*member))
				} else if name == "swarm" {
					out.WriteString("/** ")
					out.WriteString(member.Description)
					out.WriteString(" */\n")
				}
				out.WriteString("tools.")
				out.WriteString(name)
				out.WriteByte('(')
				route(member).arguments(out, *member)
				out.WriteByte(')')
				if member.Native && member.ResultAccess != "" && only == "" && (!inputsOnly || paged(member) || member.Effect == policy.Command || strings.Contains(member.ResultAccess, "value.entries")) {
					out.WriteString(" → ")
					out.WriteString(member.ResultAccess)
				} else if !inputsOnly {
					out.WriteString(" → ")
					writeActionResult(out, member)
				}
				out.WriteByte('\n')
			}
			continue
		}
		writeToolDocumentation(out, *d, only != "")
		if only == "" && d.Native && d.ResultAccess != "" && d.ArgumentType != "" {
			writeCall(out, name, d.ArgumentType, d.ResultAccess, qualifiedCall)
			continue
		}
		out.WriteString("tools.")
		writeSignature(out, *d, name)
	}
}

func optionalFields(fields []toolapi.Parameter) bool {
	for _, p := range fields {
		if p.Required {
			return false
		}
	}
	return true
}

func writeSignature(description catalogWriter, tool toolapi.Definition, name string) {
	if isIdentifier(name) {
		description.WriteString(name)
	} else {
		writeLiteral(description, name)
	}
	if tool.Native && tool.Name == "mcp" {
		description.WriteString(": <A extends " + tool.ArgumentType + ">(args:A)=>Promise<" + tool.ResultType + ">;\n")
		return
	}
	description.WriteString(": (args")
	if tool.ArgumentType == "" && (len(tool.Parameters) == 0 || tool.Native && optionalFields(tool.Parameters)) {
		description.WriteByte('?')
	}
	description.WriteString(": ")
	if tool.Native && tool.ArgumentType != "" {
		description.WriteString(tool.ArgumentType)
	} else {
		writeFields(description, tool.Parameters, tool.Native)
	}
	description.WriteString(")=>Promise<")
	if tool.Native && tool.ResultType != "" {
		writeReturnType(description, &tool)
	} else {
		description.WriteString("ToolResult<Record<string,unknown>>")
	}
	description.WriteString(">;\n")
}

func hasField(p toolapi.Parameter, name string) bool {
	return slices.ContainsFunc(p.Fields, func(f toolapi.Parameter) bool { return f.Name == name })
}

// Only native list fields have public aliases. The model, TS7 and
// catalog lookup all use the same live schema, including handoff fields.
func itemType(d toolapi.Definition, p toolapi.Parameter) string {
	if d.Native && p.Kind == toolapi.ObjectList {
		switch d.Name {
		case "delegate":
			return "SwarmTask"
		case "set_work":
			return "WorkDomain"
		}
	}
	return ""
}

func writeInputTypes(out catalogWriter, d toolapi.Definition) {
	for _, p := range d.Parameters {
		name := itemType(d, p)
		if name == "" {
			continue
		}
		out.WriteString("type " + name + " = ")
		writeFields(out, p.Fields, true)
		if d.Name == "delegate" && hasField(p, "afterReport") {
			out.WriteString("&({after?:never}|{afterReport?:never})")
		}
		out.WriteString(";\n")
	}
}

func writeDeclarations(out catalogWriter, tools []toolapi.Definition, only string, compact bool) {
	var seen []string
	for i := range tools {
		tool := &tools[i]
		if only != "" && primary(tool) != only {
			continue
		}
		writeInputTypes(out, *tool)
		if compact && tool.ResultAccess != "" && !paged(tool) {
			continue
		}
		if d := tool.ResultDeclaration; tool.Native && d != "" && !slices.Contains(seen, d) {
			out.WriteString(d)
			seen = append(seen, d)
		}
	}
}
