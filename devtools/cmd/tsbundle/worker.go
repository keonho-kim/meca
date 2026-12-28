//go:build ignore

// Purpose: Type-check one isolated Code Mode program with Microsoft's TypeScript 7 compiler.
// Pattern: Single-request compiler process with a memory-only filesystem.
// Usage: tsbundle builds this entry point in a private copy of the pinned TypeScript module.
// Related: devtools/cmd/tsbundle/main.go, internal/tools/codemode/tscompiler/compile.go.
package main

import (
	"context"
	"io"
	"os"
	"runtime/debug"

	"github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/bundled"
	"github.com/microsoft/TypeScript/tsc/internal/compiler"
	"github.com/microsoft/TypeScript/tsc/internal/core"
	"github.com/microsoft/TypeScript/tsc/internal/tsoptions"
	"github.com/microsoft/TypeScript/tsc/internal/tspath"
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
	}, tspath.CaseSensitive)
	host := compiler.NewCompilerHost(bundled.WrapFS(files), bundled.LibPath(), nil, nil, nil)
	options := &core.CompilerOptions{
		Target: core.ScriptTargetES2023, Module: core.ModuleKindES2022,
		ModuleDetection: core.ModuleDetectionKindLegacy, Lib: []string{"lib.es2023.d.ts"}, Types: []string{},
		Strict: core.TSTrue, NoResolve: core.TSTrue, ErasableSyntaxOnly: core.TSTrue,
		SingleThreaded: core.TSTrue, UseUnknownInCatchVariables: core.TSFalse,
		// Keep checking the generated API and the task. The bundled ES declarations are immutable.
		SkipDefaultLibCheck: core.TSTrue,
	}
	config := tsoptions.NewParsedCommandLine(options, []tspath.RootedFilePath{api, source}, nil, "/", files.CaseSensitivity())
	p, err := compiler.NewProgram(ctx, compiler.ProgramOptions{
		ProgramConfig: compiler.ProgramConfig{Config: config},
		ProgramHosts:  compiler.ProgramHosts{Host: host},
	})
	if err != nil {
		return &wire.Result{Message: err.Error()}
	}
	task := p.GetSourceFile(source)
	if errs := p.GetSyntacticDiagnostics(ctx, nil); len(errs) > 0 {
		r := diagnostics(errs, nil)
		r.Syntax = true
		return r
	}
	if task == nil || len(task.Statements.Nodes) != 1 || task.Statements.Nodes[0].Kind != ast.KindFunctionDeclaration || len(task.CommentDirectives) > 0 {
		return &wire.Result{Message: "Send only the function body without TypeScript suppression directives."}
	}
	if errs := p.GetProgramDiagnostics(); len(errs) > 0 {
		return diagnostics(errs, nil)
	}
	if errs := p.GetGlobalDiagnostics(ctx); len(errs) > 0 {
		return diagnostics(errs, nil)
	}
	if errs := typeErrors(task, p.GetSemanticDiagnostics(ctx, nil)); len(errs) > 0 {
		c, release := p.GetTypeCheckerForFile(ctx, task)
		defer release()
		return diagnostics(errs, c)
	}
	body := task.Statements.Nodes[0].Body()
	returnFinalValue(ctx, p, task, body.Statements())
	var js string
	result := p.Emit(ctx, compiler.EmitOptions{WriteFile: func(name tspath.RootedFilePath, text string, _ *compiler.WriteFileData) error {
		if name == "/task.js" {
			js = text
		}
		return nil
	}})
	if len(result.Diagnostics) > 0 {
		return diagnostics(result.Diagnostics, nil)
	}
	if result.EmitSkipped || js == "" {
		return &wire.Result{Message: "No JavaScript was emitted."}
	}
	out := &wire.Result{Js: js}
	if observationsOnly(body) {
		out.TerminalBatch = uint32(len(body.Statements()))
	}
	return out
}

// Only lift a final data expression. Bare calls, awaits and mutations keep
// observation semantics. The checked tree belongs to this one emit.
func returnFinalValue(ctx context.Context, p *compiler.Program, task *ast.SourceFile, statements []*ast.Node) {
	if len(statements) == 0 {
		return
	}
	last := statements[len(statements)-1]
	if !ast.IsExpressionStatement(last) {
		return
	}
	expr := last.Expression()
	value := ast.SkipOuterExpressions(expr, ast.OEKAll)
	switch value.Kind {
	case ast.KindIdentifier, ast.KindPropertyAccessExpression, ast.KindElementAccessExpression,
		ast.KindObjectLiteralExpression, ast.KindArrayLiteralExpression, ast.KindConditionalExpression,
		ast.KindTemplateExpression, ast.KindNoSubstitutionTemplateLiteral, ast.KindStringLiteral,
		ast.KindNumericLiteral, ast.KindTrueKeyword, ast.KindFalseKeyword, ast.KindNullKeyword:
	case ast.KindBinaryExpression:
		if ast.IsAssignmentOperator(value.AsBinaryExpression().OperatorToken.Kind) {
			return
		}
	case ast.KindPrefixUnaryExpression:
		if !ast.IsSignedNumericLiteral(value) {
			return
		}
	default:
		return
	}
	// Returning a promise would implicitly await a previously unawaited tool.
	c, release := p.GetTypeCheckerForFile(ctx, task)
	defer release()
	t := c.GetTypeAtLocation(expr)
	if c.GetAwaitedType(t) != t {
		return
	}
	ret := new(ast.NodeFactory).NewReturnStatement(expr)
	ret.Loc, ret.Parent = last.Loc, last.Parent
	expr.Parent = ret
	statements[len(statements)-1] = ret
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
