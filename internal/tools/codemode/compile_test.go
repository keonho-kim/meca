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

func TestActionHintRequiresAnActiveHostAction(t *testing.T) {
	defs := catalogtest.Only("read_file", "list_directory")
	for _, tc := range []struct {
		code, group string
		want        bool
	}{
		{`await tools.io.list({})`, "io", true},
		{`await tools.catalog.search()`, "catalog", true},
		{`await tools.history.list()`, "history", true},
		{`await tools.io.write({})`, "io", false},
		{`{ const tools = {io: (args: {action:"list"}) => args}; tools.io.list({}) }`, "io", false},
	} {
		result, err := (Program{Code: tc.code}).Run(t.Context(), defs, nil)
		if err == nil || result.Calls != 0 || strings.Contains(err.Error(), "tools."+tc.group+"({action:") != tc.want {
			t.Fatalf("unexpected action hint for %s: %+v %v", tc.code, result, err)
		}
	}
}

func TestToolDiagnosticsUseTheSelectedActionAndResult(t *testing.T) {
	defs := catalogtest.Only("read_file", "write_file", "execute_command", "wait_command")
	program := Program{Code: `await tools.io({action:"write",path:"a",content:"first"});
const r=await tools.command({action:"run",command:"pwd",workdir:"sensitive"});
return [r.stdout, r.stderr, r.stdout];`}
	result, err := program.Run(t.Context(), defs, nil)
	if err == nil || result.Calls != 0 || result.Problem == nil || result.Problem.Line != 2 || result.Problem.Kind != "invalid_argument" {
		t.Fatalf("expected the invalid input to block all calls: %+v %v", result, err)
	}
	message := err.Error()
	for _, field := range []string{"workdir", `action:"run"`, "command", "stdin", "mode", ".value.stdout", ".value.stderr"} {
		if !strings.Contains(message, field) {
			t.Fatalf("missing %q in %s", field, message)
		}
	}
	if strings.Contains(message, "sensitive") || strings.Contains(message, "pwd") || strings.Contains(message, "id: string") || strings.Count(message, ".value.stdout") != 1 {
		t.Fatalf("unrelated or repeated detail in %s", message)
	}
}

func TestActionInputDiagnosticsStayScoped(t *testing.T) {
	defs := catalogtest.Only("execute_command", "wait_command", "cancel_command", "list_command_runs")
	for _, tc := range []struct {
		code, want, avoid string
	}{
		{`await tools.command({command:"sensitive"})`, `"run"`, "sensitive"},
		{`await tools.command({id:"sensitive"})`, `"stop"`, "sensitive"},
		{`await tools.command({action:"run",stdin:"sensitive"})`, "command", "sensitive"},
		{`await tools.command({action:"run",command:( {x:1,extra:"sensitive"} satisfies {x:number} ).x.toString()})`, "extra", "tools.command"},
		{`{const tools={command:(a:{message:string})=>a}; tools.command({message:"x",extra:1})}`, "extra", "tools.command"},
	} {
		result, err := (Program{Code: tc.code}).Run(t.Context(), defs, nil)
		if err == nil || result.Calls != 0 || !strings.Contains(err.Error(), tc.want) || strings.Contains(err.Error(), tc.avoid) {
			t.Fatalf("unexpected argument diagnostic: %+v %v", result, err)
		}
	}
}

func TestLiteralErrorPointsToUserSource(t *testing.T) {
	result, err := (Program{Code: "const x=1;\nreturn tools.io({action:'write',path:'a',content:`open\nmore\n"}).Run(t.Context(), nil, nil)
	if err == nil || result.Problem == nil || result.Problem.Line != 2 || result.Problem.Column < 1 || result.Calls != 0 {
		t.Fatalf("missing opening delimiter position: %+v, %v", result, err)
	}
}
