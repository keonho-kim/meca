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
	Assigning bool
	Shared    Role
	Tools     []toolapi.Definition
}

const resultBinding = "const {status, value} = await "

// This contract applies at every phase, including the first delegation.
const executionContract = `One async TypeScript body. Use declared APIs only. No imports or direct I/O.
Each group is a function. Pass action inside its argument object. Destructure {status,value}. Use Promise.all for independent calls. Return selected facts.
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
	tools := c.Tools
	description.WriteString(executionContract)
	if c.Assigning {
		if !hasReportDependency(tools) {
			description.WriteString("Delegate new work, or resume a saved task for a follow-up.\n")
		} else {
			description.WriteString(`For new work, share fixed interfaces once. If a detail is undecided, let one worker provide it:
const {status,value}=await tools.swarm({action:"delegate",contract:"Shared format and names",tasks:[{objective:"Publish the remaining detail early."},{objective:"Use the detail.",afterReport:1}]})
Omit afterReport for independent work. MECA waits for the batch.
`)
		}
	} else {
		description.WriteString(`TS7 checks ES2023 before execution. No type suppression. Pages support for await. agent.name identifies you.
catalog.search(query) finds tools. catalog.describe(path) gives details. ` + historyHelp + "\n")
	}
	writeSurface(description, tools, c.Shared, "")
}

// The model and exact lookup must show the same active capabilities.
func writeSurface(out catalogWriter, tools []toolapi.Definition, shared Role, only string) {
	out.WriteString(pageTypes)
	writeDeclarations(out, tools, only)
	out.WriteString("declare const tools: {\n")
	if only == "" || only == "history" {
		if only != "" {
			out.WriteString("/** " + historyHelp + " */\n")
		}
		out.WriteString(historyAPI)
	}
	if only == "" || only == "swarm" {
		out.WriteString(shared.types())
	}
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
			// a different order. External functions retain their own contract.
			for j := i; j < len(tools); j++ {
				member := &tools[j]
				if route(member).Group != name {
					continue
				}
				if member.Name == "delegate" {
					out.WriteString("/** " + member.Description + " */\n")
				}
				writeSignature(out, *member, name)
			}
			continue
		}
		writeToolDocumentation(out, *d, only != "" || inlineHelp(*d))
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
		if d.Name != "delegate" {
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
// catalog.describe all use the same live schema, including handoff fields.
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
		if d.Name == "delegate" && hasField(p, "from") {
			out.WriteString("&({from?:never}|{session?:never})")
		}
		out.WriteString(";\n")
	}
}

func writeDeclarations(out catalogWriter, tools []toolapi.Definition, only string) {
	var seen []string
	for i := range tools {
		tool := &tools[i]
		if only != "" && primary(tool) != only {
			if only == "history" && tool.Name == "set_work" {
				writeInputTypes(out, *tool)
			}
			continue
		}
		writeInputTypes(out, *tool)
		if d := tool.ResultDeclaration; tool.Native && d != "" && !slices.Contains(seen, d) {
			out.WriteString(d)
			seen = append(seen, d)
		}
	}
}
