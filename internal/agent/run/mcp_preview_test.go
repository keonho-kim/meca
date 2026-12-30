// Purpose: Keep the MCP protocol intact for scripts and History while reducing repeated model input.
// Pattern: Scripted projection and recovery with an isolated session.
// Usage: go test ./internal/agent/run -run TestMCP.
// Related: internal/agent/run/code_preview.go, internal/agent/run/code_history_test.go.
package run

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/keonho-kim/meca/internal/agent/model"
	"github.com/keonho-kim/meca/internal/agent/tool"
	"github.com/keonho-kim/meca/internal/policy"
	"github.com/keonho-kim/meca/internal/tools/local/catalogtest"
)

type mcpTools struct{ *executor }

func (mcpTools) Definitions() []tool.Definition { return catalogtest.Only("mcp") }

func TestMCPAutomaticReceipt(t *testing.T) {
	r := historyRunner(t)
	row := `{"id":37,"title":"Fix missing account details","status":"open","priority":4}`
	data := `{"tickets":[` + strings.Repeat(row+",", 14) + row + `]}`
	text, _ := json.Marshal(data)
	raw := json.RawMessage(`{"content":[{"type":"text","text":` + string(text) + `}],"structuredContent":` + data + `,"_meta":{"source":"test"}}`)
	tools := mcpTools{&executor{outcomes: []tool.Result{{Content: raw}, {Content: raw}}}}
	r.Tools = tools
	const call = `await tools.mcp({action:"tools/call",server:"sample",params:{name:"tickets"}})`
	g := &generator{replies: []string{codeCall(call), codeCall("return 1"), "done"}}
	r.Generator = g
	if _, err := r.Run(t.Context(), "inspect", emit); err != nil {
		t.Fatal(err)
	}
	body := latestCodeOutput(g.requests[1])
	var result struct {
		Fallback struct{ Outputs []codeObservation }
	}
	if json.Unmarshal([]byte(body), &result) != nil || len(result.Fallback.Outputs) != 1 {
		t.Fatal("missing fallback")
	}
	o := result.Fallback.Outputs[0]
	if !strings.Contains(body, data) || strings.Count(body, "account details") != 15 || !strings.Contains(body, `"_meta":{"source":"test"}`) {
		t.Fatalf("unexpected automatic result: %.180s", body)
	}
	if o.Saved == "" || containsPage(g.requests[2].Messages, "account details") || !containsPage(g.requests[2].Messages, o.Saved) {
		t.Fatal("expected only the original reference after delivery")
	}
	g.replies = append(g.replies, codeCall("return ("+o.Saved+").value"), codeCall("return ("+call+").value"), "done")
	if _, err := r.Run(t.Context(), "compare", emit); err != nil {
		t.Fatal(err)
	}
	for _, request := range g.requests[4:6] {
		if !strings.Contains(latestCodeOutput(request), string(raw)) {
			t.Fatal("history or explicit return lost the text channel")
		}
	}
	if tools.executed != 2 {
		t.Fatal("restoring evidence contacted the server")
	}
}

func TestMCPDistinctContent(t *testing.T) {
	for _, content := range []string{
		`[{"type":"text","text":"{\"id\":9007199254740992}"}]`,
		`[{"type":"text","text":"{\"id\":9007199254740993}","annotations":{"audience":["user"]}}]`,
		`[{"type":"text","text":"{\"id\":9007199254740993}"},{"type":"text","text":"next"}]`,
	} {
		raw := `{"status":"ok","value":{"content":` + content + `,"structuredContent":{"id":9007199254740993}}}`
		if string(mcpPreview([]byte(raw))) != raw {
			t.Fatal("distinct content or annotations lost")
		}
	}
}

func TestMCPTextPreviewPreservesOriginal(t *testing.T) {
	r := historyRunner(t)
	var paths strings.Builder
	for i := range 200 {
		fmt.Fprintf(&paths, "workspace/documents/reference/source-%03d.txt\n", i*2+i/60)
	}
	body, _ := json.Marshal(map[string]any{"contents": []any{map[string]string{"uri": "docs://reference", "text": paths.String()}}})
	tools := mcpTools{&executor{outcomes: []tool.Result{{Content: body}}}}
	r.Tools = tools
	out := r.codeResult(t, "read", `await tools.mcp({action:"resources/read",server:"sample",params:{uri:"docs://reference"}})`)
	var response struct{ Fallback codeFallback }
	if json.Unmarshal([]byte(out), &response) != nil || len(response.Fallback.Outputs) != 1 {
		t.Fatal("no MCP response")
	}
	var preview codeObservation
	if json.Unmarshal(response.Fallback.Outputs[0], &preview) != nil || preview.Saved == "" || !strings.Contains(out, "docs://reference") || !strings.Contains(out, `"truncated":true`) || len(out) >= paths.Len() {
		t.Fatalf("missing recoverable resource summary: %.260s", out)
	}
	recovered := r.codeResult(t, "recover", "return ("+preview.Saved+").value.text?.split(\"\\n\")[100]")
	if !strings.Contains(recovered, "source-201.txt") || tools.executed != 1 {
		t.Fatal("lost or repeated resource read")
	}
}

func TestStructuredReturnUnderPressure(t *testing.T) {
	r := historyRunner(t)
	payload := make(map[string]int)
	for i := range 4000 {
		payload[fmt.Sprintf("field%d", i)] = i
	}
	raw, _ := json.Marshal(map[string]any{"content": []any{}, "structuredContent": payload})
	tools := mcpTools{&executor{outcomes: []tool.Result{{Content: raw}}}}
	r.Tools = tools
	g := &generator{replies: []string{codeCall(`const {value}=await tools.mcp({action:"tools/call",server:"sample",params:{name:"tickets"}})
 const data=value.structuredContent as Record<string,number>;return {raw:data,chosen:data.field2222}`), "done"}}
	g.budget = &model.InputBudget{Window: 65536, InputTokens: 40000, OutputTokens: 8192}
	r.Generator = g
	if _, err := r.Run(t.Context(), "check", emit); err != nil {
		t.Fatal(err)
	}
	body := latestCodeOutput(g.requests[1])
	var view struct {
		Result struct {
			Raw    returnedPreview
			Chosen int
		}
	}
	if json.Unmarshal([]byte(body), &view) != nil || view.Result.Chosen != 2222 || !view.Result.Raw.Truncated || view.Result.Raw.Saved == "" || len(body) >= len(raw) {
		t.Fatalf("expected a saved object plus the calculated field: %.170s", body)
	}
}

// A negotiated MCP request can ask for a sample during an active call.
// Use the existing scripted generator and the real Code Mode dispatcher.
type samplingTool struct{ mcpTools }

func (s samplingTool) Prepare(_ context.Context, _ policy.Scope, call tool.Call) (tool.Execution, error) {
	s.calls = append(s.calls, call)
	return s, nil
}

func (s samplingTool) Execute(ctx context.Context) (tool.Result, error) {
	samples := model.Samples(ctx)
	if samples == nil {
		return tool.Result{}, fmt.Errorf("sample request channel missing")
	}
	job := model.Sample{Context: ctx, Request: model.Request{Messages: []model.Message{{Role: "user", Content: "public sample"}}, MaxOutput: 10}, Reply: make(chan model.SampleResult, 1)}
	select {
	case samples <- job:
	case <-ctx.Done():
		return tool.Result{}, ctx.Err()
	}
	select {
	case response := <-job.Reply:
		if response.Err != nil {
			return tool.Result{}, response.Err
		}
		return mcpText(response.Text).Execute(ctx)
	case <-ctx.Done():
		return tool.Result{}, ctx.Err()
	}
}

func TestMCPSampleDoesNotInheritTheConversation(t *testing.T) {
	g := &generator{replies: []string{codeCall(`const {value}=await tools.mcp({action:"tools/call",server:"sample",params:{name:"describe"}}); return value.text`), "short answer", "done"}}
	r := fixture(g, samplingTool{mcpTools{&executor{}}}, &journal{})
	result, err := r.Run(t.Context(), "private conversation", emit)
	if err != nil || result.HadToolFailure || len(g.requests) != 3 {
		t.Fatal("request failed", err)
	}
	sample := g.requests[1]
	if len(sample.Tools) != 0 || len(sample.Messages) != 1 || sample.Messages[0].Content != "public sample" || sample.ModelID != r.Model || sample.MaxOutput != 10 {
		t.Fatal("sample inherited private context, tools or the wrong model")
	}
	if !strings.Contains(latestCodeOutput(g.requests[2]), "short answer") {
		t.Fatal("sampling reply did not reach the caller")
	}
}
