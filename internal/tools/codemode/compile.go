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
)

// Include discoverable tools omitted from the prompt and the exact path aliases
// installed by the VM. Only trusted native types enter declarations as code.
func declarations(defs []tool.Definition, shared bool) string {
	var out strings.Builder
	out.WriteString(hostTypes)
	out.WriteString(historyTypes(shared))
	writeResultTypes(&out, defs)
	out.WriteString("\ntype MecaTools = {\n")
	for _, d := range defs {
		writeSignature(&out, d, primary(&d))
	}
	out.WriteString("};\ntype ToolPaths = {\n")
	seen := map[string]bool{}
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
 search(): SearchKey[];
 search(query?:string): (SearchKey | "history")[];
 browse(path:"history"):Promise<string>;
 describe(path:string):string;
 browse():Promise<string[]>;
 browse(path:"tools", options?:{query?:string}):Promise<SearchKey[]>;
 browse(path:string, options?:Record<string,unknown>):Promise<unknown>;
};`)
	return out.String()
}

func compile(ctx context.Context, code string, defs []tool.Definition, shared bool) (string, *Problem, error) {
	if len(code) > MaxCodeBytes || strings.TrimSpace(code) == "" || !utf8.ValidString(code) {
		return "", nil, fault.New(diag.InvalidArgument, diag.CodeInvalidInput, MaxCodeBytes)
	}
	r, err := tscompiler.Compile(ctx, code, declarations(defs, shared))
	if err != nil {
		return "", nil, err
	}
	if r.JS != "" {
		return r.JS, nil, nil
	}
	p := &Problem{Phase: "preflight", Kind: "TypeError", Line: r.Line, Column: r.Column}
	message := r.Message
	switch {
	case r.Syntax:
		p.Phase, p.Kind = "parse", "syntax"
	case r.Missing != "":
		p.Kind = "ReferenceError"
		if hint := CallHint(defs, r.Missing); hint != "" {
			message += " Use " + hint + "."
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
	return "", p, fault.New(diag.InvalidArgument, diag.CodePreflight, message)
}
