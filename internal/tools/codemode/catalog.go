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
const executionContract = `Write one async TypeScript body. Use declared APIs only. No imports or direct I/O.
Destructure results as const {status, value} = await tools.history({action:"list"}). Compute locally, return only findings. Group independent calls with Promise.all.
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
			description.WriteString("For new work delegate one task. Resume saved work when requested.\n")
		} else {
			description.WriteString(`Submit independent work together. MECA waits for the batch after this script.
For a producer and consumer, submit both together, e.g.
const {status, value} = await tools.swarm({action:"delegate",tasks:[{objective:"Send the requested input, then continue."},{objective:"Use the input.",afterReport:1}]})
Omit afterReport for independent work.
`)
		}
	} else {
		description.WriteString(`TS7 checks before execution. ES2022 with Intl and text codecs. No wrappers or type suppression.
One path per call. Use [{value: files}, {value: file}] for list/read in Promise.all. For full scans use for await on the page. Check effects before retrying.
Discover via catalog.search(query) and catalog.describe(path). Your name is agent.name. ` + historyHelp + "\n")
	}
	description.WriteString(pageTypes)
	writeDeclarations(description, tools, "")
	description.WriteString("declare const tools: {\n")
	description.WriteString(historyAPI)
	description.WriteString(c.Shared.types())
	seen := map[string]bool{}
	for i := range tools {
		f := primary(&tools[i])
		if a := route(&tools[i]); a.Group != "" {
			if !seen[a.Group] {
				groupHelp(description, a.Group)
				seen[a.Group] = true
			}
			if tools[i].Name == "delegate" {
				description.WriteString("/** " + tools[i].Description + " */\n")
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
		if detailed {
			description.WriteString("/** " + resultBinding + Reference(f.name) + "(")
			for i, param := range tool.Parameters[:min(f.positional, len(tool.Parameters))] {
				if !param.Required {
					break
				}
				if i > 0 {
					description.WriteString(", ")
				}
				description.WriteString(publicKey(param.Name))
			}
			description.WriteString(") */\n")
		}
		writeFunctionHelp(description, f)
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
	if tool.Native && tool.Name == "mcp" {
		description.WriteString(": <A extends " + tool.ArgumentType + ">(args:A)=>Promise<" + tool.ResultType + ">;\n")
		return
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
			writeFields(description, tool.Parameters, tool.Native)
		}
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
		if only != "" && primary(tool).name != only {
			if (only == "team" || only == "history") && tool.Name == "set_work" {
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
