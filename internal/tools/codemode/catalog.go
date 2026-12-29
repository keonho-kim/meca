// Purpose: Assemble the model-facing code tool and documented native function catalog.
// Pattern: Pure catalog projection.
// Usage: Agent requests expose this definition while the native catalog validates inner calls.
// Related: internal/tools/codemode/catalog_documentation.go, internal/tools/codemode/catalog_types.go, internal/agent/tool/result_shape.go.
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

// This contract applies at every phase, including the first delegation.
const executionContract = `One async TypeScript body. Only listed tools and fields. No imports or direct I/O. TS7 checks before execution.
Destructure {status,value} after await. Check status. Outputs are in value. Batch independent calls with Promise.all.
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
	description.WriteString(executionContract)
	if c.Shared != Parent {
		description.WriteString(`Combine known steps. Return concise evidence. Use Map or Record<string,T> for dynamic keys.
Scripts see originals. Previews may truncate. Columns and sequences preserve order. Ranges {from..to..step} advance together. same_items_in links visible items, new_items uses zero-based indices.
ES2023. No type suppression. Pages support for await and value.nextCursor. Identity: agent.name.
`)
	}
	c.writeSurface(description, "")
}

// actions visits precisely the callable contracts for this decision. The VM
// binds host operations by index and handles script-local actions directly.
func (c Catalog) actions(yield func(action) bool) {
	for i := range c.Tools {
		d := &c.Tools[i]
		if !yield(route(d)) {
			return
		}
	}
	channel := c.Shared.channelActions()
	for i := range channel {
		d := &channel[i]
		if !yield(action{toolapi.Action{Group: d.Name}, d}) {
			return
		}
	}
	for i := range lookups {
		d := &lookups[i]
		if d.Name == "history" && !c.Shared.hasHistory() {
			continue
		}
		if !yield(action{toolapi.Action{Group: d.Name}, d}) {
			return
		}
	}
}

func (c Catalog) writeSurface(out catalogWriter, only string) {
	shared := c.Shared
	if only == "history" {
		out.WriteString(shared.resultTypes())
	} else if only != "" {
		out.WriteString(resultTypes)
		if shared.hasHistory() {
			out.WriteString(pageTypes)
		}
	}
	writeDeclarations(out, c.Tools, only, only == "")
	if only == "" || only == "swarm" {
		out.WriteString(shared.declarations())
	}
	if only == "catalog" {
		out.WriteString("type SearchKey = `tools.${string}`;\n")
	}
	appHelp := false
	for a := range c.actions {
		name := a.name()
		if only != "" && only != name {
			continue
		}
		if !a.Native && !appHelp {
			out.WriteString("/** Use the registered tool name as action. Pass its original fields inside args. */\n")
			appHelp = true
		}
		a.writeCall(out, only != "")
	}
}

// Default and on-demand help use the same public arguments and post-await
// result. Full help adds the details and precise TypeScript declaration.
func (a action) writeCall(out catalogWriter, detail bool) {
	a.writeHelp(out, detail)
	name := a.name()
	if isIdentifier(name) {
		out.WriteString("tools.")
		out.WriteString(name)
	} else {
		out.WriteString(Reference(name))
	}
	out.WriteByte('(')
	a.arguments(out)
	out.WriteString(") → ")
	result := a.result()
	if result.Outline == "" {
		out.WriteString(result.Type)
	} else {
		out.WriteString(result.Outline)
		if detail {
			out.WriteString("  // TS7 ")
			out.WriteString(result.Type)
		}
	}
	out.WriteByte('\n')
}

func optionalFields(fields []toolapi.Parameter) bool {
	for _, p := range fields {
		if p.Required {
			return false
		}
	}
	return true
}

// Standalone native calls with discriminated inputs can select their
// return type by the actual argument. Grouped calls use ActionGroup.
func (a action) writeSignature(out catalogWriter) {
	d := a.Definition
	name := a.name()
	if isIdentifier(name) {
		out.WriteString(name)
	} else {
		writeLiteral(out, name)
	}
	if d.Native && d.ArgumentType != "" {
		out.WriteString(": <A extends ")
		a.arguments(out)
		out.WriteString(">(args:A)")
	} else {
		out.WriteString(": (args")
		if optionalFields(d.Parameters) {
			out.WriteByte('?')
		}
		out.WriteString(": ")
		a.arguments(out)
		out.WriteByte(')')
	}
	out.WriteString("=>Promise<")
	out.WriteString(a.result().Type)
	out.WriteString(">;\n")
}

func writeInputTypes(out catalogWriter, d *toolapi.Definition) {
	if !d.Native {
		return
	}
	for _, p := range d.Parameters {
		if p.Item == nil {
			continue
		}
		out.WriteString("type " + p.Item.Name + " = ")
		writeFields(out, p.Fields, true)
		out.WriteString(p.Item.Constraint)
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
		writeInputTypes(out, tool)
		if compact && tool.Returns.Outline != "" && !paged(tool) {
			continue
		}
		if d := tool.Returns.Declaration; tool.Native && d != "" && !slices.Contains(seen, d) {
			out.WriteString(d)
			seen = append(seen, d)
		}
	}
}
