//go:build ignore

// Purpose: Type-check one isolated Code Mode program with Microsoft's TypeScript 7 compiler.
// Pattern: Single-request compiler process with a memory-only filesystem.
// Usage: tsbundle builds this entry point in a private copy of the pinned TypeScript module.
// Related: devtools/cmd/tsbundle/main.go, internal/tools/codemode/tscompiler/compile.go.
package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"runtime/debug"
	"strings"
	"unicode/utf8"

	"github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/astnav"
	"github.com/microsoft/TypeScript/tsc/internal/bundled"
	"github.com/microsoft/TypeScript/tsc/internal/compiler"
	"github.com/microsoft/TypeScript/tsc/internal/core"
	tsdiag "github.com/microsoft/TypeScript/tsc/internal/diagnostics"
	"github.com/microsoft/TypeScript/tsc/internal/diagnosticwriter"
	"github.com/microsoft/TypeScript/tsc/internal/locale"
	"github.com/microsoft/TypeScript/tsc/internal/scanner"
	"github.com/microsoft/TypeScript/tsc/internal/tsoptions"
	"github.com/microsoft/TypeScript/tsc/internal/vfs/vfstest"
	"github.com/microsoft/TypeScript/tsc/internal/wire"
	"google.golang.org/protobuf/proto"
)

func main() {
	debug.SetMaxStack(16 << 20)
	var request wire.Request
	data, err := io.ReadAll(os.Stdin)
	if err != nil || proto.Unmarshal(data, &request) != nil {
		os.Exit(2)
	}
	out, err := proto.Marshal(compile(request.Code, request.Types))
	if err != nil {
		os.Exit(2)
	}
	if _, err = os.Stdout.Write(out); err != nil {
		os.Exit(2)
	}
}

const source = "/task.ts"
const api = "/api.d.ts"

func compile(code, types string) *wire.Result {
	ctx := context.Background()
	files := vfstest.FromMap(map[string]string{
		source: "async function __meca(tools: MecaTools & ToolPaths) {\n" + code + "\n}",
		api:    types,
	}, true)
	host := compiler.NewCompilerHost("/", bundled.WrapFS(files), bundled.LibPath(), nil, nil)
	options := &core.CompilerOptions{
		Target: core.ScriptTargetES2022, Module: core.ModuleKindES2022,
		ModuleDetection: core.ModuleDetectionKindLegacy, Lib: []string{"lib.es2022.d.ts"}, Types: []string{},
		Strict: core.TSTrue, NoResolve: core.TSTrue, ErasableSyntaxOnly: core.TSTrue,
		SingleThreaded: core.TSTrue, UseUnknownInCatchVariables: core.TSFalse,
		// Keep checking the generated API and the task. The bundled ES declarations are immutable.
		SkipDefaultLibCheck: core.TSTrue,
	}
	p := compiler.NewProgram(compiler.ProgramOptions{
		Config: &tsoptions.ParsedCommandLine{ParsedConfig: &core.ParsedOptions{
			FileNames: []string{api, source}, CompilerOptions: options,
		}}, Host: host,
	})
	task := p.GetSourceFile(source)
	if errs := p.GetSyntacticDiagnostics(ctx, nil); len(errs) > 0 {
		r := diagnostics(errs)
		r.Syntax = true
		return r
	}
	if task == nil || len(task.Statements.Nodes) != 1 || task.Statements.Nodes[0].Kind != ast.KindFunctionDeclaration || len(task.CommentDirectives) > 0 {
		return &wire.Result{Message: "Send only the function body without TypeScript suppression directives."}
	}
	if errs := p.GetProgramDiagnostics(); len(errs) > 0 {
		return diagnostics(errs)
	}
	if errs := p.GetGlobalDiagnostics(ctx); len(errs) > 0 {
		return diagnostics(errs)
	}
	if errs := typeErrors(task, p.GetSemanticDiagnostics(ctx, nil)); len(errs) > 0 {
		r := diagnostics(errs)
		if errs[0].File() == task {
			diagnosticContext(r, ctx, p, task, errs[0])
		}
		return r
	}
	var js string
	result := p.Emit(ctx, compiler.EmitOptions{WriteFile: func(name, text string, _ *compiler.WriteFileData) error {
		if name == "/task.js" {
			js = text
		}
		return nil
	}})
	if len(result.Diagnostics) > 0 {
		return diagnostics(result.Diagnostics)
	}
	if result.EmitSkipped || js == "" {
		return &wire.Result{Message: "No JavaScript was emitted."}
	}
	body := task.Statements.Nodes[0].Body()
	discarded := observationsOnly(body)
	return &wire.Result{Js: js, ObserveOnly: discarded, TerminalBatch: discarded && len(body.Statements()) == 1}
}

// Only complete scripts made of discarded direct awaits can skip reply data.
// Nested calls, branches, bindings and any value consumer use the normal path.
func observationsOnly(body *ast.Node) bool {
	var nested ast.Visitor
	nested = func(n *ast.Node) bool { return ast.IsCallExpression(n) || n.ForEachChild(nested) }
	direct := func(n *ast.Node) bool {
		if !ast.IsCallExpression(n) || !ast.IsPropertyAccessExpression(n.Expression()) {
			return false
		}
		receiver := n.Expression().Expression()
		return ast.IsIdentifier(receiver) && receiver.Text() == "tools" && !n.ForEachChild(nested)
	}
	for _, stmt := range body.Statements() {
		if !ast.IsExpressionStatement(stmt) || !ast.IsAwaitExpression(stmt.Expression()) {
			return false
		}
		n := stmt.Expression().Expression()
		if direct(n) {
			continue
		}
		if !ast.IsCallExpression(n) || !ast.IsPropertyAccessExpression(n.Expression()) {
			return false
		}
		member := n.Expression().AsPropertyAccessExpression()
		if !ast.IsIdentifier(member.Expression) || member.Expression.Text() != "Promise" || member.Name().Text() != "all" {
			return false
		}
		args := n.Arguments()
		if len(args) != 1 || !ast.IsArrayLiteralExpression(args[0]) {
			return false
		}
		for _, item := range args[0].Elements() {
			if !direct(item) {
				return false
			}
		}
	}
	return true
}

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
func diagnostics(items []*ast.Diagnostic) *wire.Result {
	r := &wire.Result{}
	var text strings.Builder
	for i, d := range items {
		if i >= 16 || text.Len() >= 16<<10 {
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
		diagnosticwriter.WriteFlattenedASTDiagnosticMessage(&text, d, "\n", locale.Default)
	}
	r.Message = text.String()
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

// Derive hints from the actual receiver and symbols in this script.
func diagnosticContext(r *wire.Result, ctx context.Context, p *compiler.Program, task *ast.SourceFile, d *ast.Diagnostic) {
	token := astnav.GetTokenAtPosition(task, d.Pos())
	if token == nil || token.Parent == nil {
		return
	}
	c, release := p.GetTypeCheckerForFile(ctx, task)
	defer release()
	if ast.IsPropertyAccessExpression(token.Parent) && token.Parent.AsPropertyAccessExpression().Name() == token {
		receiver := c.GetTypeAtLocation(token.Parent.AsPropertyAccessExpression().Expression)
		if receiver != nil && c.GetPropertyOfType(receiver, token.Text()) == nil {
			var fields []string
			var nested []string
			for _, symbol := range c.GetPropertiesOfType(receiver) {
				if len(symbol.Name) > 64 || !scanner.IsIdentifierText(symbol.Name, core.LanguageVariantStandard) {
					continue
				}
				if len(fields) == 12 {
					nested = nil
					fields = append(fields, "…")
					break
				}
				fields = append(fields, symbol.Name)
				// Suggest only a unique, required field one level below the receiver.
				// The checker owns the shape, including instantiated generics.
				if symbol.Flags&ast.SymbolFlagsOptional != 0 {
					continue
				}
				t := c.GetTypeOfPropertyOfType(receiver, symbol.Name)
				if t != nil && c.GetPropertyOfType(t, token.Text()) != nil {
					nested = append(nested, symbol.Name)
				}
			}
			if len(nested) == 1 {
				r.Message += "\nMatching property: ." + nested[0] + "." + token.Text()
			} else if len(fields) > 0 {
				r.Message += "\nAvailable properties: " + strings.Join(fields, ", ")
			}
			return
		}
	} else if ast.IsIdentifier(token) && ast.IsExpressionNode(token) && c.GetSymbolAtLocation(token) == nil {
		r.Missing = token.Text()
		sym := c.ResolveName("catalog", token, ast.SymbolFlagsValue, false)
		if sym == nil || sym.ValueDeclaration == nil || ast.GetSourceFileOfNode(sym.ValueDeclaration) != p.GetSourceFile(api) {
			return
		}
		if c.GetPropertyOfType(c.GetTypeOfSymbol(sym), r.Missing) != nil {
			r.Message += " Use catalog." + r.Missing + "."
		}
		return
	}
	call := token
	for call != nil && !ast.IsCallExpression(call) {
		call = call.Parent
	}
	if call == nil || !ast.IsPropertyAccessExpression(call.AsCallExpression().Expression) {
		return
	}
	member := call.AsCallExpression().Expression.AsPropertyAccessExpression()
	if !ast.IsIdentifier(member.Expression) || !ast.IsIdentifier(member.Name()) {
		return
	}
	// A local object named tools must not receive hints for the host parameter.
	sym := c.GetSymbolAtLocation(member.Expression)
	if sym == nil || sym.ValueDeclaration != task.Statements.Nodes[0].Parameters()[0] {
		return
	}
	// A valid argument can contain an error in a nested expression.
	sig := c.GetResolvedSignature(call)
	if sig != nil && len(call.Arguments()) <= len(sig.Parameters()) {
		for i, arg := range call.Arguments() {
			if d.Pos() < arg.Pos() || d.Pos() >= arg.End() {
				continue
			}
			expected := c.GetContextualTypeForArgumentAtIndex(call, i)
			if expected != nil && c.IsTypeAssignableTo(c.GetTypeAtLocation(arg), expected) {
				return
			}
		}
	}
	r.Tool = member.Name().Text()
}
