// Purpose: Verify cancellation during tool execution and byte-bounded JSON returns.
// Pattern: Controlled cancellation and boundary-value behavior tests.
// Usage: go test ./internal/tools/codemode.
// Related: internal/tools/codemode/runtime.go, internal/tools/codemode/engine.go.
package codemode

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/keonho-kim/meca/internal/agent/board"
)

func TestCancellationWhileWorkerAwaitsHistory(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	program := Program{Code: `await tools.history({action:"list"});return 1`, History: func(context.Context, string, string, int, board.Query) ([]byte, error) {
		cancel()
		return []byte(`{"items":[]}`), nil
	}}
	_, err := program.Run(ctx, nil, nil)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected cancellation, got %v", err)
	}
}

func TestReturnedJSONUsesUTF8ByteLimit(t *testing.T) {
	for _, test := range []struct {
		name, code string
		accepted   bool
	}{
		{"ascii boundary", `return "x".repeat(4*1024*1024-2);`, true},
		{"unicode within limit", `return "한".repeat(300000);`, true},
		{"unicode exceeds limit", `return "한".repeat(1500000);`, false},
		{"surrogate pair exceeds limit", `return "😀".repeat(1100000);`, false},
		{"oversized return", `return "x".repeat(8*1024*1024);`, false},
		{"mutated builtins", `Reflect.set(JSON, "stringify", () => "0"); Reflect.set(globalThis,"encodeURIComponent", () => ""); Reflect.set(globalThis,"unescape", () => ""); Reflect.set(RegExp.prototype,"exec", () => [""]); return "한".repeat(1500000);`, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			result, err := (Program{Code: test.code}).Run(t.Context(), nil, nil)
			if (err == nil) != test.accepted {
				t.Fatalf("accepted=%v bytes=%d err=%v", test.accepted, len(result.Value), err)
			}
			if len(result.Value) > MaxResultBytes {
				t.Fatal("oversized result escaped the runtime")
			}
			if err != nil && (len(result.Value) != 0 || result.ToolRejected) {
				t.Fatal("oversized JSON must fail at the script boundary without a partial result")
			}
		})
	}
}

func TestScriptHostOutputAndTimerDelivery(t *testing.T) {
	t.Setenv("MECA_TEST_SECRET", "host-only")
	result, err := (Program{Directory: "/project", Code: `
 const canceled=setTimeout(()=>console.error("unexpected"),0);
 clearTimeout(canceled);
 process.nextTick(()=>process.stdout.write("begin "));
 await new Promise(resolve=>setTimeout(resolve,1));
 console.log({path:process.cwd()});
 function logLater(message) { console.error(message); }
 setTimeout(logLater,0,"end");
 return process.env.MECA_TEST_SECRET ?? "isolated";
 `}).Run(t.Context(), nil, nil)
	var output struct{ Stdout, Stderr string }
	if err != nil || string(result.Value) != `"isolated"` || json.Unmarshal(result.Console, &output) != nil || output.Stdout != "begin {\"path\":\"/project\"}\n" || output.Stderr != "end\n" {
		t.Fatalf("%s %s %v", result.Value, result.Console, err)
	}
}

func TestPropertyDiagnosticUsesInferredFields(t *testing.T) {
	_, err := (Program{Code: `const page={details:{rows:["a"]},revision:2};return page.rows`}).Run(t.Context(), nil, nil)
	if err == nil || !strings.Contains(err.Error(), "details.rows") {
		t.Fatal(err)
	}
}

func TestOversizedConsolePreservesOutputAndReturn(t *testing.T) {
	result, err := (Program{Code: `
		console.log("before");
		console.error("start🙂"+"x".repeat(5 * 1024 * 1024)+"한글end");
		return process.stdout.write("after");
	`}).Run(t.Context(), nil, nil)
	var out struct {
		Stdout, Stderr string
		Truncated      bool
	}
	if err != nil || string(result.Value) != "false" || json.Unmarshal(result.Console, &out) != nil || !out.Truncated || out.Stdout != "before\n" || !strings.HasPrefix(out.Stderr, "start🙂") || !strings.HasSuffix(out.Stderr, "한글end\n") || len(out.Stderr) > maxConsoleBytes {
		t.Fatalf("unexpected console result: returned %s, captured %d bytes, err %v", result.Value, len(result.Console), err)
	}
}
