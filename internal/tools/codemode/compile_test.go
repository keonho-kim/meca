// Purpose: Check the compiler boundary before any tool can run.
// Pattern: Code Mode integration tests with observable host effects.
// Usage: go test ./internal/tools/codemode.
// Related: internal/tools/codemode/compile.go, devtools/cmd/tsbundle/worker.go.
package codemode

import (
	"context"
	"strings"
	"testing"

	"github.com/keonho-kim/meca/internal/tools/local/catalogtest"
)

func TestTypeErrorsPreventEarlierEffects(t *testing.T) {
	defs := catalogtest.Only("read_file", "write_file")
	for _, bad := range []string{
		`const file=await tools.io({action:"read",path:"a"}); return file.text`,
		`await tools.io({action:"read",path:12})`,
		`return await tools.absent()`,
		`return await import("os")`,
		"// @ts-ignore\nreturn tools.absent()",
		"}; function injected() { return 1",
	} {
		result, err := (Program{Code: `await tools.io({action:"write",path:"a",content:"first"});` + bad}).Run(t.Context(), defs, replyScript(func(context.Context, []Call) ([]Reply, error) {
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
	program := Program{Code: `await tools.io({action:"read",path:12});
await tools.io({action:"write",path:"x",content:false});`}
	result, err := program.Run(t.Context(), defs, nil)
	if err == nil || result.Calls != 0 || !strings.Contains(err.Error(), "boolean") || !strings.Contains(err.Error(), "number") {
		t.Fatal("expected both call sites before execution", result, err)
	}
}

func TestLiteralErrorPointsToUserSource(t *testing.T) {
	result, err := (Program{Code: "const x=1;\nreturn tools.io({action:'write',path:'a',content:`open\nmore\n"}).Run(t.Context(), nil, nil)
	if err == nil || result.Problem == nil || result.Problem.Line != 2 || result.Problem.Column < 1 || result.Calls != 0 {
		t.Fatalf("missing opening delimiter position: %+v, %v", result, err)
	}
}
