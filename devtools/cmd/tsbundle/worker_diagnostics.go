//go:build ignore

// Purpose: Format bounded TypeScript diagnostics with hints from the active tool types.
// Pattern: Compiler diagnostic projection.
// Usage: tsbundle builds this file with the isolated worker.
// Related: devtools/cmd/tsbundle/worker.go, internal/tools/codemode/compile.go.
package main

import (
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/astnav"
	"github.com/microsoft/TypeScript/tsc/internal/checker"
	"github.com/microsoft/TypeScript/tsc/internal/core"
	tsdiag "github.com/microsoft/TypeScript/tsc/internal/diagnostics"
	"github.com/microsoft/TypeScript/tsc/internal/diagnosticwriter"
	"github.com/microsoft/TypeScript/tsc/internal/locale"
	"github.com/microsoft/TypeScript/tsc/internal/scanner"
	"github.com/microsoft/TypeScript/tsc/internal/wire"
)

// Keep strict inference for growing arrays. Optional local annotations must
// not mask any tool, declaration or expression error from the same pass.
func typeErrors(task *ast.SourceFile, items []*ast.Diagnostic) []*ast.Diagnostic {
	var kept []*ast.Diagnostic
	for _, d := range items {
		if d.File() == task {
			switch d.Code() {
			case tsdiag.Parameter_0_implicitly_has_an_1_type.Code(),
				tsdiag.Variable_0_implicitly_has_an_1_type.Code(),
				tsdiag.Variable_0_implicitly_has_type_1_in_some_locations_where_its_type_cannot_be_determined.Code():
				continue
			}
		}
		kept = append(kept, d)
	}
	return kept
}

// Preserve the first location for the UI. The worker owns compiler formatting.
func diagnostics(items []*ast.Diagnostic, c *checker.Checker) *wire.Result {
	const maxBytes = 16 << 10
	seen := make(map[string]bool)
	r := &wire.Result{}
	var text strings.Builder
	for i, d := range items {
		if i >= 16 || text.Len() >= maxBytes {
			text.WriteString("\nAdditional diagnostics omitted.")
			break
		}
		line, col := location(d)
		if i == 0 {
			r.Line, r.Column = int32(line), int32(col)
		} else {
			text.WriteByte('\n')
		}
		if line > 0 {
			fmt.Fprintf(&text, "%d:%d ", line, col)
		}
		fmt.Fprintf(&text, "TS%d: ", d.Code())
		var h hint
		if c != nil && d.File() != nil && d.File().FileName() == source {
			h = diagnosticContext(c, d)
		}
		if i == 0 {
			r.Tool, r.Missing = h.tool, h.missing
		}
		if h.problem == "" {
			diagnosticwriter.WriteFlattenedASTDiagnosticMessage(&text, d, "\n", locale.Default)
		} else {
			text.WriteString(h.problem)
		}
		if h.text != "" && !seen[h.text] && text.Len()+len(h.text)+1 <= maxBytes {
			text.WriteByte('\n')
			text.WriteString(h.text)
			seen[h.text] = true
		}
	}
	r.Message = text.String()
	if len(r.Message) > maxBytes {
		r.Message = strings.ToValidUTF8(r.Message[:maxBytes], "")
	}
	return r
}

// The async wrapper adds a single line before the submitted function body.
func location(d *ast.Diagnostic) (int, int) {
	f := d.File()
	if f == nil || f.FileName() != source {
		return 0, 0
	}
	pos := min(d.Pos(), len(f.Text()))
	if token := astnav.FindPrecedingToken(f, pos); token != nil && ast.IsUnterminatedLiteral(token) {
		pos = scanner.GetTokenPosOfNode(token, f, false)
	}
	if pos > len(f.Text())-2 {
		return 0, 0
	}
	line, b := scanner.GetECMALineAndByteOffsetOfPosition(f, pos)
	return line, 1 + utf8.RuneCountInString(f.Text()[pos-b:pos])
}

type hint struct {
	tool, missing, problem, text string
}

// Derive hints from the actual receiver and symbols in this script.
func diagnosticContext(c *checker.Checker, d *ast.Diagnostic) hint {
	task := d.File()
	token := astnav.GetTokenAtPosition(task, d.Pos())
	if token == nil || token.Parent == nil {
		return hint{}
	}
	if ast.IsPropertyAccessExpression(token.Parent) && token.Parent.Name() == token {
		expr := token.Parent.Expression()
		receiver := c.GetTypeAtLocation(expr)
		if receiver != nil && c.GetPropertyOfType(receiver, token.Text()) == nil {
			if group := hostMember(c, task, expr); group != "" && hasAction(c, receiver, token.Text()) {
				return hint{text: fmt.Sprintf("Use tools.%s({action:%q, ...}).", group, token.Text())}
			}
			return hint{text: propertyHint(c, receiver, token.Text())}
		}
	} else if ast.IsIdentifier(token) && ast.IsExpressionNode(token) && c.GetSymbolAtLocation(token) == nil {
		return hint{missing: token.Text()}
	}
	call := ast.FindAncestor(token, ast.IsCallExpression)
	if call == nil {
		return hint{}
	}
	name := hostMember(c, task, call.Expression())
	if name == "" {
		return hint{}
	}
	h := hint{tool: name}
	// A valid argument can contain an error in a nested expression.
	sig := c.GetResolvedSignature(call)
	if sig == nil || len(call.Arguments()) > len(sig.Parameters()) {
		return h
	}
	for i, arg := range call.Arguments() {
		if d.Pos() < arg.Pos() || d.Pos() >= arg.End() {
			continue
		}
		expected := c.GetContextualTypeForArgumentAtIndex(call, i)
		if expected == nil {
			return hint{}
		}
		// Fresh literal excess checks are stricter than structural assignability.
		// Only describe a top-level input, never an expression nested inside it.
		if ast.IsObjectLiteralExpression(arg) && (token.Parent == arg ||
			token.Parent.Parent == arg && token.Parent.Name() == token) {
			switch d.Code() {
			case tsdiag.Object_literal_may_only_specify_known_properties_and_0_does_not_exist_in_type_1.Code(),
				tsdiag.Object_literal_may_only_specify_known_properties_but_0_does_not_exist_in_type_1_Did_you_mean_to_write_2.Code():
				h.problem = "Remove the unsupported field"
				if key := ast.GetTextOfPropertyName(token); safeField(key) {
					h.problem += " " + key
				}
			case tsdiag.Argument_of_type_0_is_not_assignable_to_parameter_of_type_1.Code():
				h.problem = "Invalid arguments"
			case tsdiag.Type_0_is_not_assignable_to_type_1.Code():
				// Keep TS7's field-level type mismatch.
			default:
				return h
			}
			h.text = argumentFields(c, name, arg, c.GetReducedType(expected))
			if h.text == "" {
				h.problem = ""
			}
			return h
		}
		if c.IsTypeAssignableTo(c.GetTypeAtLocation(arg), expected) {
			return hint{}
		}
	}
	return h
}

func safeField(name string) bool {
	return name != "" && len(name) <= 64 && scanner.IsIdentifierText(name, core.LanguageVariantStandard)
}

// Use the selected signature, never user-supplied values. For ambiguous
// actions report only common fields and their declared alternatives.
func argumentFields(c *checker.Checker, name string, arg *ast.Node, expected *checker.Type) string {
	if expected.IsUnion() {
		var variants []*checker.Type
		for _, t := range expected.Distributed() {
			if c.IsTypeInvalidDueToUnionDiscriminant(t, arg) {
				continue
			}
			variants = append(variants, t)
		}
		if len(variants) == 0 {
			return ""
		}
		expected = c.GetReducedType(c.GetUnionType(variants))
	}
	var required, optional []string
	for _, p := range c.GetPropertiesOfType(expected) {
		key := p.Name()
		if !safeField(key) {
			return ""
		}
		t := c.GetTypeOfPropertyOfType(expected, key)
		if p.Flags()&ast.SymbolFlagsOptional != 0 {
			if t != c.GetUndefinedType() {
				optional = append(optional, key)
			}
			continue
		}
		if t != nil {
			options := t.Distributed()
			if len(options) > 0 && len(options) <= 12 && !slices.ContainsFunc(options, func(v *checker.Type) bool {
				return !v.IsStringLiteral() || !safeField(v.AsLiteralType().Value().(string))
			}) {
				key += ":" + c.TypeToString(t)
			}
		}
		required = append(required, key)
	}
	if len(required) == 0 {
		return ""
	}
	text := "tools." + name + " requires " + strings.Join(required, ", ")
	if len(optional) != 0 {
		text += ". Optional fields: " + strings.Join(optional, ", ")
	}
	return text
}

// A local object named tools must not receive hints for the host parameter.
func hostMember(c *checker.Checker, task *ast.SourceFile, node *ast.Node) string {
	if !ast.IsPropertyAccessExpression(node) || !ast.IsIdentifier(node.Expression()) || !ast.IsIdentifier(node.Name()) {
		return ""
	}
	sym := c.GetSymbolAtLocation(node.Expression())
	if sym == nil || sym.ValueDeclaration() != task.Statements.Nodes[0].Parameters()[0] {
		return ""
	}
	return node.Name().Text()
}

// Only suggest an action declared by the active function's input type.
func hasAction(c *checker.Checker, fn *checker.Type, name string) bool {
	for _, sig := range c.GetSignaturesOfType(fn, checker.SignatureKindCall) {
		if len(sig.Parameters()) != 1 {
			continue
		}
		arg := c.GetTypeOfSymbol(sig.Parameters()[0])
		action := c.GetTypeOfPropertyOfType(arg, "action")
		if action == nil {
			continue
		}
		if constraint := c.GetBaseConstraintOfType(action); constraint != nil {
			action = constraint
		}
		for _, t := range action.Distributed() {
			if t.IsStringLiteral() && t.AsLiteralType().Value() == name {
				return true
			}
		}
	}
	return false
}

func propertyHint(c *checker.Checker, receiver *checker.Type, name string) string {
	var fields []string
	var nested []string
	for _, symbol := range c.GetPropertiesOfType(receiver) {
		field := symbol.Name()
		if !safeField(field) {
			continue
		}
		if len(fields) == 12 {
			nested = nil
			fields = append(fields, "…")
			break
		}
		fields = append(fields, field)
		// Suggest only a unique, required field one level below the receiver.
		// The checker owns the shape, including instantiated generics.
		if symbol.Flags()&ast.SymbolFlagsOptional != 0 {
			continue
		}
		t := c.GetTypeOfPropertyOfType(receiver, field)
		if t != nil && c.GetPropertyOfType(t, name) != nil {
			nested = append(nested, field)
		}
	}
	if len(nested) == 1 {
		return "Matching property: ." + nested[0] + "." + name
	}
	if len(fields) > 0 {
		return "Available properties: " + strings.Join(fields, ", ")
	}
	return ""
}
