// Purpose: Assemble the model-facing code tool and documented native function catalog.
// Pattern: Pure catalog projection.
// Usage: Agent requests expose this definition while the native catalog validates inner calls.
// Related: internal/tools/codemode/catalog_documentation.go, internal/tools/codemode/catalog_types.go, internal/tools/codemode/catalog_results.go.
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
const executionContract = `One async TypeScript body. Use declared APIs only. No imports or direct I/O.
Call tools functions with one action object. Omit unused fields. Results wrap data in value. Destructure {status,value} and return selected facts. Batch independent calls with Promise.all.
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
		writeSurface(description, tools, c.Shared, "")
		return
	}
	if c.Shared == Child && canIndexActions(tools) {
		c.writeWorkerIndex(description)
		return
	}
	description.WriteString(`TS7 checks ES2023 before execution. No type suppression. Pages support for await. agent.name identifies you.
Search tools by query or describe a path ("runtime" for script APIs). ` + historyHelp + "\n")
	writeSurface(description, tools, c.Shared, "")
}

// The model and exact lookup must show the same active capabilities.
func writeSurface(out catalogWriter, tools []toolapi.Definition, shared Role, only string) {
	out.WriteString(shared.resultTypes())
	writeDeclarations(out, tools, only)
	if only == "" || only == "swarm" {
		out.WriteString(shared.declarations())
	}
	if only == "" || only == "catalog" {
		out.WriteString("type SearchKey = `tools.${string}`;\n")
	}
	out.WriteString("declare const tools: {\n")
	if only == "" || only == "catalog" {
		out.WriteString(catalogAPI)
	}
	if shared.hasHistory() && (only == "" || only == "history") {
		if only != "" {
			out.WriteString("/** " + historyHelp + " */\n")
		}
		out.WriteString(historyAPI)
	}
	if only == "" || only == "swarm" {
		out.WriteString(shared.types())
	}
	writeFunctions(out, tools, only, false)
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
				} else if member.Name == "delegate" {
					out.WriteString("/** " + member.Description + " */\n")
				}
				if inputsOnly {
					out.WriteString(name + "(args:")
					route(member).arguments(out, *member)
					out.WriteString(")\n")
				} else {
					writeSignature(out, *member, name)
				}
			}
			continue
		}
		writeToolDocumentation(out, *d, only != "")
		writeSignature(out, *d, name)
	}
	out.WriteString("};")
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
	if a := route(&tool); a.Group != "" {
		a.signature(description, tool)
		return
	}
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

func hasReportDependency(tools []toolapi.Definition) bool {
	for _, d := range tools {
		if !d.Native || d.Name != "delegate" {
			continue
		}
		for _, p := range d.Parameters {
			if p.Name == "tasks" {
				return hasField(p, "afterReport")
			}
		}
	}
	return false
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

func writeDeclarations(out catalogWriter, tools []toolapi.Definition, only string) {
	var seen []string
	for i := range tools {
		tool := &tools[i]
		if only != "" && primary(tool) != only {
			continue
		}
		writeInputTypes(out, *tool)
		if d := tool.ResultDeclaration; tool.Native && d != "" && !slices.Contains(seen, d) {
			out.WriteString(d)
			seen = append(seen, d)
		}
	}
}
