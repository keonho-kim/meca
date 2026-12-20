// Purpose: Check the compiler boundary before any tool can run.
// Pattern: Code Mode integration tests with observable host effects.
// Usage: go test ./internal/tools/codemode.
// Related: internal/tools/codemode/compile.go, devtools/cmd/tsbundle/worker.go.
package codemode

import (
	"context"
	"strings"
	"testing"

	toolapi "github.com/keonho-kim/meca/internal/agent/tool"
	"github.com/keonho-kim/meca/internal/tools/local/catalogtest"
)

func TestDirectMistakesPreventEarlierEffects(t *testing.T) {
	defs := []toolapi.Definition{{Name: "write"}, {Name: "read", Parameters: []toolapi.Parameter{{Name: "path", Kind: toolapi.Text, Required: true, MaxBytes: 128}}}}
	for _, tail := range []string{
		`return await tools.absent({})`, `return await tools.read({})`, `return await tools.read({path:5})`,
		`return await read({path:"x"})`, `setTimeout("invalid",2)`,
		"tools.write({content: `Reject ``bool`` values`})", `"literal"("arg")`,
	} {
		result, err := (Program{Code: "await tools.write({});\n" + tail}).Run(t.Context(), defs, replyScript(func(context.Context, []Call) ([]Reply, error) {
			t.Fatal("unexpected host effect before " + tail)
			return nil, nil
		}))
		if err == nil || result.Calls != 0 || result.Problem == nil || result.Problem.Phase != "preflight" {
			t.Fatalf("%s: %+v %v", tail, result, err)
		}
	}
}

func TestCallableTemplateTagsRemainValid(t *testing.T) {
	result, err := (Program{Code: "const tag = (_: TemplateStringsArray) => String.raw; return tag`first``second`;"}).Run(t.Context(), nil, nil)
	if err != nil || string(result.Value) != `"second"` {
		t.Fatal(string(result.Value), err)
	}
}

func TestTypeErrorsPreventEarlierEffects(t *testing.T) {
	defs := catalogtest.Only("read_file", "write_file")
	for _, bad := range []string{
		`const file=await tools.read("a"); return file.text`,
		`const paths=["a"];return tools.read(paths)`,
		`return tools.read("a").content`,
		`return await tools.write("b",content)`,
		`return await import("os")`,
		"// @ts-ignore\nreturn tools.absent()",
		"}; function injected() { return 1",
	} {
		result, err := (Program{Code: `await tools.write("a","first");` + bad}).Run(t.Context(), defs, replyScript(func(context.Context, []Call) ([]Reply, error) {
			t.Fatal("unexpected host effect before " + bad)
			return nil, nil
		}))
		if err == nil || result.Calls != 0 || result.Problem == nil {
			t.Fatalf("%s: %+v %v", bad, result, err)
		}
	}
}

func TestIndependentTypeErrorsAreReportedTogether(t *testing.T) {
	defs := catalogtest.Only("read_file", "write_file")
	program := Program{Code: `await tools.read(12);
await tools.write("x",false);`}
	result, err := program.Run(t.Context(), defs, nil)
	if err == nil || result.Calls != 0 || !strings.Contains(err.Error(), "tools.read(path:string") || !strings.Contains(err.Error(), "2:") || !strings.Contains(err.Error(), "boolean") || !strings.Contains(err.Error(), "number") {
		t.Fatal("expected both call sites before execution", result, err)
	}
}

func TestLiteralErrorPointsToUserSource(t *testing.T) {
	result, err := (Program{Code: "const x=1;\nreturn tools.write('a', `open\nmore\n"}).Run(t.Context(), nil, nil)
	if err == nil || result.Problem == nil || result.Problem.Line != 2 || result.Problem.Column != 25 || result.Calls != 0 {
		t.Fatalf("missing opening delimiter position: %+v, %v", result, err)
	}
}

func TestCompilerDistinguishesLocalAndHostCalls(t *testing.T) {
	defs := catalogtest.Only("read_file")
	for _, code := range []string{
		`{ const tools={read(n:number){return n}}; tools.read("file") }`,
		`await tools.read(1 + true)`,
	} {
		result, err := (Program{Code: code}).Run(t.Context(), defs, nil)
		if err == nil || result.Calls != 0 || strings.Contains(err.Error(), "Expected tools.read(") {
			t.Fatal("local type error attributed to a host signature", err)
		}
	}
}
