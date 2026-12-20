// Purpose: Check TypeScript against the current executable tool contracts and report source errors.
// Pattern: Code Mode compiler boundary.
// Usage: Program.Run obtains JavaScript only after successful compilation.
// Related: internal/tools/codemode/catalog.go, internal/tools/codemode/tscompiler/compile.go.
package codemode

import (
	"context"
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
func swarmDeclaration(out *strings.Builder, defs []tool.Definition, role Role) bool {
	start := out.Len()
	begin := func() {
		if start == out.Len() {
			out.WriteString("type SwarmCall = [")
		} else {
			out.WriteString("|[")
		}
	}
	for _, a := range role.actions() {
		begin()
		out.WriteString(a.args + "," + a.result + "]")
	}
	for _, d := range defs {
		a := route(&d)
		if a.Group != "swarm" {
			continue
		}
		begin()
		a.arguments(out, d)
		out.WriteByte(',')
		if d.ResultType == "" {
			out.WriteString("unknown")
		} else {
			writeReturnType(out, &d)
		}
		out.WriteByte(']')
	}
	if start == out.Len() {
		return false
	}
	out.WriteString(";\n")
	return true
}

// Include discoverable tools omitted from the prompt and the exact path aliases
// installed by the VM. Only trusted native types enter declarations as code.
func declarations(defs []tool.Definition, shared Role) string {
	var out strings.Builder
	out.WriteString(hostTypes)
	out.WriteString(pageTypes + "declare const agent: {readonly name:string};\n")
	writeDeclarations(&out, defs, "")
	swarm := swarmDeclaration(&out, defs, shared)
	out.WriteString("\ntype MecaTools = {\n")
	out.WriteString(historyAPI)
	if swarm {
		out.WriteString(`swarm<A extends SwarmCall[0]["action"]>(args:SwarmCall[0]&{action:A}): Promise<Extract<SwarmCall,[{action:A},unknown]>[1]>;` + "\n")
	}
	for _, d := range defs {
		if route(&d).Group == "swarm" {
			continue
		}
		writeSignature(&out, d, primary(&d))
	}
	out.WriteString("};\ntype ToolPaths = {\n")
	out.WriteString(`"tools.history":MecaTools["history"];`)
	seen := map[string]bool{}
	if swarm {
		out.WriteString(`"tools.swarm":MecaTools["swarm"];`)
		seen["swarm"] = true
	}
	seen["history"] = true
	for _, d := range defs {
		name := primary(&d).name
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
 browse():Promise<ToolResult<Entries<string>>>;
 browse(path:"tools", options?:{query?:string}):Promise<ToolResult<Entries<SearchKey>>>;
 browse(path:"runtime"):Promise<ToolResult<TextValue>>;
`)
	out.WriteString(" browse(path:`tools/${string}` | SearchKey):Promise<ToolResult<TextValue>>;\n")
	for i := range defs {
		d := &defs[i]
		if !d.Native {
			continue
		}
		switch d.Name {
		case "search_skills":
			out.WriteString(` browse(path:"skills",options?:{query?:string;cursor?:string}):Promise<`)
			writeReturnType(&out, d)
			out.WriteString(">;\n")
		case "mcp":
			out.WriteString(" browse(path:\"mcp\"):Promise<ToolResult<Entries<McpServer>>>;\n")
		}
	}
	out.WriteString(` browse(path:string, options?:Record<string,unknown>):Promise<ToolResult<Record<string,unknown>>>;
};`)
	return out.String()
}

func compile(ctx context.Context, code string, defs []tool.Definition, shared Role) (*wire.Result, *Problem, error) {
	if len(code) > MaxCodeBytes || strings.TrimSpace(code) == "" || !utf8.ValidString(code) {
		return nil, nil, fault.New(diag.InvalidArgument, diag.CodeInvalidInput, MaxCodeBytes)
	}
	r, err := tscompiler.Compile(ctx, code, declarations(defs, shared))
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
		if hint := CallHint(defs, r.Missing); hint != "" {
			message += " Use " + hint + "."
		} else {
			message += "\n" + executionContract
		}
	case r.Tool != "":
		if hint := CallHint(defs, r.Tool); hint != "" {
			p.Kind = "invalid_argument"
			message += "\nExpected " + hint + "."
		}
	}
	if len(message) > MaxErrorBytes {
		message = strings.ToValidUTF8(message[:MaxErrorBytes], "")
	}
	return nil, p, fault.New(diag.InvalidArgument, diag.CodePreflight, message)
}
