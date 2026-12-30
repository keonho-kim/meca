// Purpose: Verify only valid native calls reach tool preparation.
// Pattern: Runtime trust-boundary test.
// Usage: go test ./internal/agent/run -run TestNativeEntry.
// Related: internal/agent/tool/arguments.go, internal/agent/run/codemode.go, internal/agent/run/context.go.
package run

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	modelapi "github.com/keonho-kim/meca/internal/agent/model"
	"github.com/keonho-kim/meca/internal/agent/modeltest"
	runrecord "github.com/keonho-kim/meca/internal/agent/record"
	toolapi "github.com/keonho-kim/meca/internal/agent/tool"
)

func TestNativeEntryRejectsUnknownToolAndExtraArguments(t *testing.T) {
	g := &generator{replies: []string{
		`native:{"name":"codemode","arguments":{"code":"await tools.io({action:'write',path:'wrong',content:'bad'})","content":"unused"}}`,
		nativeCall("missing_tool", nil),
		nativeCall("inspect_fixture", map[string]any{"path": "a", "unexpected": true}),
		nativeCall("inspect_fixture", map[string]any{"path": "a"}), "Review the file",
	}}
	e, j := &executor{}, &journal{}
	result, err := fixture(g, e, j).Run(context.Background(), "inspect", emit)
	if err != nil || result.Status != runrecord.Answered || e.prepared != 1 || e.calls[0].Name != "inspect_fixture" {
		t.Fatalf("result=%+v calls=%+v err=%v", result, e.calls, err)
	}
	for index := range g.requests {
		if len(g.requests[index].Tools) == 0 {
			t.Fatal("native definitions missing from request")
		}
	}
	if len(g.requests) != 5 {
		t.Fatal("unexpected separate grounding generation")
	}
}

func TestNativeEntryRedirectsInnerToolToCodeMode(t *testing.T) {
	g := &generator{replies: []string{
		`native:{"name":"inspect_fixture","arguments":{"path":"a"}}`,
		codeCall(`return await tools.app({action:"inspect_fixture",args:{path:"a"}})`), "Done",
	}}
	e := &executor{}
	result, err := fixture(g, e, &journal{}).Run(t.Context(), "inspect", emit)
	if err != nil || result.Status != runrecord.Answered || e.executed != 1 || len(g.requests) < 2 {
		t.Fatalf("result=%+v calls=%+v err=%v", result, e.calls, err)
	}
	for _, m := range g.requests[1].Messages {
		if m.Role == "tool" && strings.Contains(m.Content, "codemode") && strings.Contains(m.Content, "tools.app(") {
			return
		}
	}
	t.Fatal("missing code-mode correction")
}

func TestNativeEntryRejectsMultipleScriptsBeforeEffectsAndAcceptsOneCorrection(t *testing.T) {
	r := batchRunner(t, nil)
	root := r.project
	script := func(id, source string) toolapi.Call {
		return batchCall(id, "codemode", map[string]any{"code": source})
	}
	turn := 0
	r.Generator = modeltest.Generator(func(_ context.Context, req modelapi.Request, send func(modelapi.Event) error) error {
		turn++
		switch turn {
		case 1:
			return send(modelapi.Event{Done: true, Calls: []toolapi.Call{
				script("a", `await tools.io({action:"write",path:"first",content:"premature"})`),
				script("b", `await tools.io({action:"write",path:"second",content:"premature"})`),
			}})
		case 2:
			if entries, err := os.ReadDir(root); err != nil || len(entries) != 0 {
				t.Fatalf("effects before correction: %v %v", entries, err)
			}
			var rejected []string
			for _, m := range req.Messages {
				if m.Role == "tool" && strings.Contains(m.Content, `"executed":false`) {
					rejected = append(rejected, m.ToolCallID)
				}
			}
			if strings.Join(rejected, ",") != "a,b" {
				t.Fatalf("non-execution receipts: %v", rejected)
			}
			return send(modelapi.Event{Done: true, Calls: []toolapi.Call{
				script("c", `return await Promise.all([tools.io({action:"write",path:"first",content:"ok"}), tools.io({action:"write",path:"second",content:"ok"})])`),
			}})
		default:
			return send(modelapi.Event{Done: true, Delta: "Done"})
		}
	})
	if _, err := r.Run(t.Context(), "write both", emit); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"first", "second"} {
		if body, err := os.ReadFile(filepath.Join(root, path)); err != nil || string(body) != "ok" {
			t.Fatalf("%s: %q %v", path, body, err)
		}
	}
}
