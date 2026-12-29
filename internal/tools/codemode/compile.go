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

	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	"github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/tools/codemode/tscompiler"
	"github.com/keonho-kim/meca/internal/tools/codemode/tscompiler/wire"
)

// A single discriminated input keeps diagnostics on the invalid field,
// including when the last available action has unrelated arguments.
func (c Catalog) actionTypes(out *strings.Builder) []string {
	var groups []string
	for a := range c.actions {
		if a.Group != "" && !slices.Contains(groups, a.Group) {
			groups = append(groups, a.Group)
		}
	}
	for _, group := range groups {
		out.WriteString("type Calls_" + group + " = never")
		for a := range c.actions {
			if a.Group != group {
				continue
			}
			out.WriteString("|[")
			a.arguments(out)
			out.WriteByte(',')
			out.WriteString(a.result().Type)
			out.WriteByte(']')
		}
		out.WriteString(";\n")
	}
	return groups
}

// Only trusted native types enter declarations as code.
func (c Catalog) declarations() string {
	var out strings.Builder
	out.WriteString(hostTypes)
	out.WriteString(c.Shared.resultTypes() + "declare const agent: {readonly name:string};\n")
	out.WriteString(c.Shared.declarations())
	writeDeclarations(&out, c.Tools, "", false)
	groups := c.actionTypes(&out)
	out.WriteString(`type ActionResult<C,A> = C extends [{action:infer V},infer R] ? A extends V ? R : never : never;
type ActionGroup<C extends [{action:string},unknown]> = <A extends C[0]["action"]>(args:C[0]&{action:A}) => Promise<ActionResult<C,A>>;
type MecaTools = {
`)
	for _, name := range groups {
		out.WriteString(name + ":ActionGroup<Calls_" + name + ">;\n")
	}
	for a := range c.actions {
		if a.Group == "" {
			a.writeSignature(&out)
		}
	}
	out.WriteString("};\ntype ToolPaths = {[K in keyof MecaTools as `tools.${K}`]:MecaTools[K]};\ntype SearchKey = keyof ToolPaths;\n")
	return out.String()
}

func (b *Bindings) compile(ctx context.Context, code string) (*wire.Result, *Problem, error) {
	if len(code) > MaxCodeBytes || strings.TrimSpace(code) == "" || !utf8.ValidString(code) {
		return nil, nil, fault.New(diag.InvalidArgument, diag.CodeInvalidInput, MaxCodeBytes)
	}
	b.once.Do(func() {
		b.types = b.catalog.declarations()
		b.entries = bindings(b.catalog.Tools)
	})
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
		p.Kind = "invalid_argument"
	}
	if len(message) > MaxErrorBytes {
		message = strings.ToValidUTF8(message[:MaxErrorBytes], "")
	}
	return nil, p, fault.New(diag.InvalidArgument, diag.CodePreflight, message)
}
