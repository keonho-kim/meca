// Purpose: Verify invalid multi-call batches receive paired failures without partial execution.
// Pattern: Runtime trust-boundary test.
// Usage: go test ./internal/agent/run -run TestNativeBatch.
// Related: internal/agent/run/tool_reply.go, internal/agent/run/codemode.go.
package run

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	modelapi "github.com/keonho-kim/meca/internal/agent/model"
	runrecord "github.com/keonho-kim/meca/internal/agent/record"
	toolapi "github.com/keonho-kim/meca/internal/agent/tool"
)

type batchGenerator struct{ requests []modelapi.Request }

func (g *batchGenerator) Generate(_ context.Context, request modelapi.Request, emit func(modelapi.Event) error) error {
	g.requests = append(g.requests, request)
	if len(g.requests) > 1 {
		return emit(modelapi.Event{Delta: "Correct the invalid operation", Done: true})
	}
	// Exercise runtime validation on a value whose type is only known at execution.
	args, _ := json.Marshal(map[string]string{"code": `const value=JSON.parse('{}'); return await Promise.all([tools.io({action:"write",path:"a",content:"first"}),tools.io({action:"write",path:"b",content:value.content}),tools.app({action:"inspect_fixture",args:{path:value}})])`})
	return emit(modelapi.Event{Done: true, Calls: []toolapi.Call{{ID: "pair", Name: "codemode", Arguments: args}}})
}
func TestNativeBatchRejectsInvalidArgumentsBeforeAnyPreparation(t *testing.T) {
	g, e, j := &batchGenerator{}, &executor{}, &journal{}
	r := fixture(&generator{}, e, j)
	r.Generator = g
	result, err := r.Run(context.Background(), "create two files", emit)
	if err != nil || e.prepared != 0 || e.executed != 0 || result.Status != runrecord.Answered || !result.HadToolFailure || len(g.requests) != 2 {
		t.Fatalf("result=%+v prepared=%d executed=%d: %v", result, e.prepared, e.executed, err)
	}
	results := map[string]string{}
	for _, event := range innerOutcomes(j) {
		if event.Call.Name == "write_file" {
			results[callText(*event.Call, "path")] = event.Text
		} else {
			results[event.Call.Name] = event.Text
		}
	}
	if len(results) != 3 || !strings.Contains(results["a"], "Another call in this wave") || !strings.Contains(results["b"], "content") || !strings.Contains(results["b"], "missing") {
		t.Fatalf("misattributed paired rejection: %v", results)
	}
	report := latestCodeOutput(g.requests[1])
	if !strings.Contains(report, `"tool":"io","action":"write"`) || !strings.Contains(report, `"tool":"app","action":"inspect_fixture"`) ||
		!strings.Contains(report, `tools.io({action:\"write\", ...}) content`) || !strings.Contains(report, `tools.app({action:\"inspect_fixture\",args:{...}}) args.path`) {
		t.Fatal("missing parallel correction", report)
	}
}

func TestRejectedBatchCommitsFeedbackWithItsAssistantCall(t *testing.T) {
	g, e, j := &batchGenerator{}, &executor{}, &journal{failKind: "tool_failed"}
	r := fixture(&generator{}, e, j)
	r.Generator = g
	if _, err := r.Run(t.Context(), "Create two files.", emit); err == nil || e.prepared != 0 || len(g.requests) != 1 {
		t.Fatalf("failed rejection save did not stop before preparation: requests=%d prepared=%d err=%v", len(g.requests), e.prepared, err)
	}
	for _, message := range j.messages {
		if message.Role == "tool" {
			t.Fatalf("partial rejected call group committed: %+v", message)
		}
	}
}
