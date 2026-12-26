// Purpose: Check TypeScript against the current executable tool contracts and report source errors.
// Pattern: Code Mode compiler boundary.
// Usage: Program.Run obtains JavaScript only after successful compilation.
// Related: internal/tools/codemode/catalog.go, internal/tools/codemode/tscompiler/compile.go.
package codemode

import (
	"context"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/keonho-kim/meca/internal/agent/tool"
	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	"github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/tools/codemode/tscompiler"
	"github.com/keonho-kim/meca/internal/tools/codemode/tscompiler/wire"
)

// A single discriminated input keeps diagnostics on the invalid field,
// including when the last available action has unrelated arguments.
func actionTypes(out *strings.Builder, defs []tool.Definition, role Role) []string {
	var groups []string
	if role != 0 {
		groups = append(groups, "swarm")
	}
	for i := range defs {
		group := route(&defs[i]).Group
		if group != "" && group != "history" && !slices.Contains(groups, group) {
			groups = append(groups, group)
		}
	}
	for _, group := range groups {
		out.WriteString("type Calls_" + group + " = never")
		if group == "swarm" {
			for _, a := range role.actions() {
				out.WriteString("|[" + a.args + "," + a.result + "]")
			}
		}
		for i := range defs {
			d := &defs[i]
			a := route(d)
			if a.Group != group {
				continue
			}
			out.WriteString("|[")
			a.arguments(out, *d)
			out.WriteByte(',')
			writeActionResult(out, d)
			out.WriteByte(']')
		}
		out.WriteString(";\n")
	}
	return groups
}

// Include discoverable tools omitted from the prompt and the exact path aliases
// installed by the VM. Only trusted native types enter declarations as code.
func declarations(defs []tool.Definition, shared Role) string {
	var out strings.Builder
	out.WriteString(hostTypes)
	out.WriteString(pageTypes + "declare const agent: {readonly name:string};\n")
	out.WriteString(shared.declarations())
	writeDeclarations(&out, defs, "")
	groups := actionTypes(&out, defs, shared)
	out.WriteString(`type ActionResult<C,A> = C extends [{action:infer V},infer R] ? A extends V ? R : never : never;`)
	out.WriteString("\ntype MecaTools = {\n")
	out.WriteString(historyAPI)
	for _, name := range groups {
		calls := "Calls_" + name
		out.WriteString(name + "<A extends " + calls + "[0][\"action\"]>(args:" + calls + "[0]&{action:A}): Promise<ActionResult<" + calls + ",A>>;\n")
	}
	for _, d := range defs {
		if group := route(&d).Group; group != "" && group != "history" {
			continue
		}
		writeSignature(&out, d, primary(&d))
	}
	out.WriteString("};\ntype ToolPaths = {\n")
	out.WriteString(`"tools.history":MecaTools["history"];`)
	seen := map[string]bool{}
	if shared != 0 {
		out.WriteString(`"tools.swarm":MecaTools["swarm"];`)
		seen["swarm"] = true
	}
	seen["history"] = true
	for _, d := range defs {
		name := primary(&d)
		if seen[name] {
			continue
		}
		seen[name] = true
		writeLiteral(&out, Reference(name))
		out.WriteString(": MecaTools[")
		writeLiteral(&out, name)
		out.WriteString("];\n")
	}
	out.WriteString("} & Record<SearchKey, (...args: unknown[]) => Promise<unknown>>;\n")
	out.WriteString("type SearchKey = `tools.${string}` | `tools[${string}]`;\n")
	out.WriteString(`declare const catalog: {
 search(query?:string): Promise<ToolResult<Entries<SearchKey>>>;
 describe(path:string):Promise<ToolResult<TextValue>>;
};`)
	return out.String()
}

func (b *Bindings) compile(ctx context.Context, code string) (*wire.Result, *Problem, error) {
	if len(code) > MaxCodeBytes || strings.TrimSpace(code) == "" || !utf8.ValidString(code) {
		return nil, nil, fault.New(diag.InvalidArgument, diag.CodeInvalidInput, MaxCodeBytes)
	}
	b.prepare()
	r, err := tscompiler.Compile(ctx, code, b.types)
	if err != nil {
		return nil, nil, err
	}
	if r.Js != "" {
		return r, nil, nil
	}
	p := &Problem{Phase: "preflight", Kind: "TypeError", Line: int(r.Line), Column: int(r.Column)}
	message := r.Message
	switch {
	case r.Syntax:
		p.Phase, p.Kind = "parse", "syntax"
	case r.Missing != "":
		p.Kind = "ReferenceError"
		if hint := CallHint(b.catalog.Tools, r.Missing); hint != "" {
			message += " Use " + hint + "."
		} else {
			message += "\n" + executionContract
		}
	case r.Tool != "":
		if hint := CallHint(b.catalog.Tools, r.Tool); hint != "" {
			p.Kind = "invalid_argument"
			message += "\nExpected " + hint + "."
		}
	}
	if len(message) > MaxErrorBytes {
		message = strings.ToValidUTF8(message[:MaxErrorBytes], "")
	}
	return nil, p, fault.New(diag.InvalidArgument, diag.CodePreflight, message)
}
