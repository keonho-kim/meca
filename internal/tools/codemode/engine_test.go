// Purpose: Verify compiled TypeScript calls, isolation and bounded execution.
// Pattern: Functional tests with deterministic host tool callbacks.
// Usage: go test ./internal/tools/codemode.
// Related: internal/tools/codemode/engine.go, internal/tools/codemode/compile.go.
package codemode

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	toolapi "github.com/keonho-kim/meca/internal/agent/tool"
	"github.com/keonho-kim/meca/internal/tools/local/catalogtest"
)

func TestTypeScriptComposesAndFiltersToolResults(t *testing.T) {
	var seen []string
	result, err := (Program{Code: `
		const items: number[] = await tools.list({});
		const selected: number[] = [];
		for (const id of items) {
			const item = await tools.read({id});
			if (item.active) selected.push(id);
		}
		return selected;
	`}).Run(t.Context(), []toolapi.Definition{{Name: "list", Native: true, Returns: toolapi.ResultShape{Type: "number[]"}}, {Name: "read", Native: true, Returns: toolapi.ResultShape{Type: "{active:boolean}"}}}, replyScript(func(_ context.Context, calls []Call) ([]Reply, error) {
		if len(calls) != 1 {
			t.Fatalf("dependent calls were batched: %+v", calls)
		}
		c := calls[0]
		seen = append(seen, c.Name)
		if c.Name == "list" {
			return []Reply{{Value: json.RawMessage(`[1,2,3]`)}}, nil
		}
		return []Reply{{Value: json.RawMessage(`{"active":` + map[bool]string{true: "true", false: "false"}[string(c.Arguments) == `{"id":2}`] + `}`)}}, nil
	}))
	if err != nil || string(result.Value) != `[2]` || strings.Join(seen, ",") != "list,read,read,read" {
		t.Fatalf("result=%s calls=%v err=%v", result.Value, seen, err)
	}
}

func TestDynamicCallbackKeepsToolChecks(t *testing.T) {
	defs := catalogtest.Only("execute_command")
	result, err := (Program{Code: `const out=[];out.push("a");return JSON.parse('[{"x":1}]').map(s=>s.x);`}).Run(t.Context(), defs, nil)
	if err != nil || string(result.Value) != "[1]" {
		t.Fatal(err, string(result.Value))
	}
	result, err = (Program{Code: `return JSON.parse('[1]').map(s=>tools.command({action:"run",command:42}))`}).Run(t.Context(), defs, nil)
	if err == nil || result.Calls != 0 || result.Problem == nil || result.Problem.Kind != "invalid_argument" {
		t.Fatal("missing shell type error", err)
	}
}

func TestPromisesBatchIndependentCallsAndFreezeArguments(t *testing.T) {
	result, err := (Program{Code: `
		const args = {id: 1};
		const a = tools.read(args); args.id = 9;
		const b = tools.read({id: 2});
		return await Promise.all([a, b]);
	`}).Run(t.Context(), []toolapi.Definition{{Name: "read", Native: true}}, replyScript(func(_ context.Context, calls []Call) ([]Reply, error) {
		if len(calls) != 2 || string(calls[0].Arguments) != `{"id":1}` || string(calls[1].Arguments) != `{"id":2}` {
			t.Fatalf("calls=%+v", calls)
		}
		return []Reply{{Value: json.RawMessage(`1`)}, {Value: json.RawMessage(`2`)}}, nil
	}))
	if err != nil || string(result.Value) != `[1,2]` {
		t.Fatalf("%s %v", result.Value, err)
	}
}

func TestReturnValueDistinguishesUndefinedFromJSONValues(t *testing.T) {
	for _, test := range []struct {
		code, value string
		defined     bool
	}{
		{`const value = 5;`, "null", false},
		{`const value = 5; value`, "5", true},
		{`const r = {value: {text: "ready"}}; r.value.text; // selected`, `"ready"`, true},
		{`const rows: number[] = [2, 4]; ({count: rows.length, last: rows.at(-1)})`, `{"count":2,"last":4}`, true},
		{`let count = 0; count += 1;`, "null", false},
		{`const rows: number[] = []; rows.push(1)`, "null", false},
		{`if (true) return 0; 42`, "0", true},
		{`return null;`, "null", true},
		{`return false;`, "false", true},
		{`return {};`, "{}", true},
	} {
		t.Run(test.code, func(t *testing.T) {
			result, err := (Program{Code: test.code}).Run(t.Context(), nil, nil)
			if err != nil || result.Defined != test.defined || string(result.Value) != test.value {
				t.Fatalf("result=%+v err=%v", result, err)
			}
		})
	}
}

func TestToolFailureCanBeHandledButHostTerminationCannot(t *testing.T) {
	result, err := (Program{Code: `try { await tools.read({}); } catch (e) { return e.output; }`}).Run(t.Context(), []toolapi.Definition{{Name: "read", Native: true}}, replyScript(func(context.Context, []Call) ([]Reply, error) {
		return []Reply{{Value: json.RawMessage(`{"partial":true}`), Error: "read failed"}}, nil
	}))
	if err != nil || string(result.Value) != `{"partial":true}` {
		t.Fatalf("%s %v", result.Value, err)
	}
	// A script can handle the tool rejection and then fail independently.
	result, err = (Program{Code: `try { await tools.read({}); } catch (e) { throw new Error(e.message); }`}).Run(t.Context(), []toolapi.Definition{{Name: "read", Native: true}}, replyScript(func(context.Context, []Call) ([]Reply, error) {
		return []Reply{{Error: "read failed"}}, nil
	}))
	if err == nil || result.ToolRejected {
		t.Fatalf("independent JavaScript failure lost: %+v %v", result, err)
	}
	stopped := errors.New("host execution stopped")
	calls := 0
	_, err = (Program{Code: `try { await tools.read({}); } catch {} await tools.read({}); return true;`}).Run(t.Context(), []toolapi.Definition{{Name: "read", Native: true}}, replyScript(func(context.Context, []Call) ([]Reply, error) {
		calls++
		return nil, stopped
	}))
	if !errors.Is(err, stopped) || calls != 1 {
		t.Fatalf("calls=%d err=%v", calls, err)
	}
}

func TestShellReceivesStandardInput(t *testing.T) {
	defs := catalogtest.Only("execute_command")
	calls := 0
	dispatch := replyScript(func(_ context.Context, batch []Call) ([]Reply, error) {
		calls += len(batch)
		var args struct{ Command, Stdin string }
		if len(batch) != 1 || json.Unmarshal(batch[0].Arguments, &args) != nil || args.Command != "cat" || args.Stdin != "한글" {
			t.Fatal("command or stdin changed", batch)
		}
		return []Reply{{Value: json.RawMessage(`{}`)}}, nil
	})
	result, err := (Program{Code: `return await tools.command({action:"run",command:"cat","stdin":"한글");`}).Run(t.Context(), defs, dispatch)
	if err == nil || calls != 0 || result.Problem == nil || result.Problem.Phase != "parse" {
		t.Fatal(err, calls)
	}
	_, err = (Program{Code: `return await tools.command({action:"run",command:"cat",stdin:"한글"});`}).Run(t.Context(), defs, dispatch)
	if err != nil || calls != 1 {
		t.Fatal(err, calls)
	}
}

func TestInvalidOrUnawaitedProgramsDoNotExecuteTools(t *testing.T) {
	for _, code := range []string{
		`await tools.read({}); const = ;`,
		`tools.read({}); return 1;`,
		`const pending = tools.read({}); pending`,
		`await new Promise(() => {});`,
		`await tools.read({value: 1n});`,
	} {
		t.Run(code, func(t *testing.T) {
			_, err := (Program{Code: code}).Run(t.Context(), []toolapi.Definition{{Name: "read", Native: true}}, replyScript(func(context.Context, []Call) ([]Reply, error) { t.Fatal("unexpected effect"); return nil, nil }))
			if err == nil {
				t.Fatal("invalid program succeeded")
			}
		})
	}
}

func TestRuntimeFailureRetainsOneCompletedHostCall(t *testing.T) {
	committed := 0
	result, err := (Program{Code: `await tools.write({value:1}); throw new Error("after write");`}).Run(t.Context(), []toolapi.Definition{{Name: "write", Native: true}}, replyScript(func(context.Context, []Call) ([]Reply, error) {
		committed++
		return []Reply{{Value: json.RawMessage(`{"changed":true}`)}}, nil
	}))
	if err == nil || !strings.Contains(err.Error(), "after write") || committed != 1 || result.Calls != 1 {
		t.Fatalf("committed=%d calls=%d error=%v", committed, result.Calls, err)
	}
}

func TestUnboundToolFeedbackRespectsAvailableCapabilities(t *testing.T) {
	defs := catalogtest.Only("load_skill")
	for _, tc := range []struct{ code, hint string }{
		{`return await load_skill("meca:backend")`, "tools.skill("},
		{`return describe("load_skill")`, `tools.catalog({action:"describe"`},
		{`return catalog.search()`, "tools.catalog("},
		{`return await write_file({})`, ""},
	} {
		result, err := (Program{Code: tc.code}).Run(t.Context(), defs, nil)
		if err == nil || result.Calls != 0 || result.Problem == nil || result.Problem.Kind != "ReferenceError" ||
			!strings.Contains(err.Error(), tc.hint) || strings.Contains(err.Error(), "tools.write_file") {
			t.Fatalf("%s: calls=%d error=%v", tc.code, result.Calls, err)
		}
	}
}

func TestUnicodeInIsolatedWorker(t *testing.T) {
	result, err := (Program{Code: `const s="한👩‍💻é";
 const text=new TextDecoder().decode(new TextEncoder().encode(s));
 return [...new Intl.Segmenter("ko",{granularity:"grapheme"}).segment(text)].length;`}).Run(t.Context(), nil, nil)
	if err != nil || string(result.Value) != "3" {
		t.Fatal(string(result.Value), err)
	}
}

func TestRuntimeHasNoAmbientHostCapabilities(t *testing.T) {
	result, err := (Program{Code: `return ["require","fetch","std","os"].map(key => typeof Reflect.get(globalThis,key));`}).Run(t.Context(), nil, nil)
	if err != nil || string(result.Value) != `["undefined","undefined","undefined","undefined"]` {
		t.Fatalf("%s %v", result.Value, err)
	}
	if _, err := (Program{Code: `return await import("std");`}).Run(t.Context(), nil, nil); err == nil {
		t.Fatal("host module loader was exposed")
	}
}

func TestRuntimeCancellationAndResourceLimits(t *testing.T) {
	t.Run("cancellation", func(t *testing.T) {
		for _, code := range []string{`while (true) {}`, `while (true) { await Promise.resolve(); }`} {
			ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
			_, err := (Program{Code: code}).Run(ctx, nil, nil)
			cancel()
			if !errors.Is(err, context.DeadlineExceeded) {
				t.Fatalf("%v", err)
			}
		}
	})
	for name, code := range map[string]string{
		"memory": `const arrays = []; while(true) arrays.push(new Uint8Array(1024*1024));`,
		"stack":  `function f() { return f(); } return f();`,
		"output": `return "x".repeat(5*1024*1024);`,
	} {
		t.Run(name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
			defer cancel()
			if _, err := (Program{Code: code}).Run(ctx, nil, nil); err == nil || errors.Is(err, context.DeadlineExceeded) {
				t.Fatal("resource limit was not enforced")
			}
		})
	}
}

func TestThrownMessagesAreBounded(t *testing.T) {
	_, err := (Program{Code: `throw new Error("detail".repeat(200000));`}).Run(t.Context(), nil, nil)
	if err == nil {
		t.Fatal("throw did not fail execution")
	}
	if len(err.Error()) > 20<<10 {
		t.Fatalf("unbounded thrown message: %d bytes", len(err.Error()))
	}
}

func TestConcurrentPeersKeepTheirOwnScriptEnvironment(t *testing.T) {
	bindings := (Catalog{Tools: catalogtest.Only("execute_command")}).Bind()
	for _, name := range []string{"Aiko", "Rina"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			p := Program{AgentName: name, Directory: "/" + name, Code: `return [agent.name, process.cwd()]`}
			result, err := bindings.Run(t.Context(), p, nil)
			var got []string
			if err != nil || json.Unmarshal(result.Value, &got) != nil || len(got) != 2 || got[0] != name || got[1] != p.Directory {
				t.Fatalf("peer %s received %s, error %v", name, result.Value, err)
			}
		})
	}
}
