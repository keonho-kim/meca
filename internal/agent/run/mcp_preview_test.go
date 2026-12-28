// Purpose: Keep the MCP protocol intact for scripts and History while reducing repeated model input.
// Pattern: Scripted projection and recovery with an isolated session.
// Usage: go test ./internal/agent/run -run TestMCP.
// Related: internal/agent/run/code_preview.go, internal/agent/run/code_history_test.go.
package run

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/keonho-kim/meca/internal/agent/tool"
	"github.com/keonho-kim/meca/internal/tools/local/catalogtest"
)

type mcpTools struct{ *executor }

func (mcpTools) Definitions() []tool.Definition { return catalogtest.Only("mcp") }

func TestMCPAutomaticReceipt(t *testing.T) {
	r, _, _, _ := historyRunner(t)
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
	t.Setenv("HOME", t.TempDir())
	r, _, _, _ := historyRunner(t)
	var paths strings.Builder
	for i := range 200 {
		fmt.Fprintf(&paths, "workspace/documents/reference/source-%03d.txt\n", i*2+i/60)
	}
	body, _ := json.Marshal(map[string]any{"contents": []any{map[string]string{"uri": "docs://reference", "text": paths.String()}}})
	tools := mcpTools{&executor{outcomes: []tool.Result{{Content: body}}}}
	r.Tools = tools
	g := &generator{replies: []string{codeCall(`await tools.mcp({action:"resources/read",server:"sample",params:{uri:"docs://reference"}})`), "done"}}
	r.Generator = g
	if _, err := r.Run(t.Context(), "read", emit); err != nil {
		t.Fatal(err)
	}
	var response struct{ Fallback codeFallback }
	out := latestCodeOutput(g.requests[1])
	if json.Unmarshal([]byte(out), &response) != nil || len(response.Fallback.Outputs) != 1 {
		t.Fatal("no MCP response")
	}
	var preview codeObservation
	if json.Unmarshal(response.Fallback.Outputs[0], &preview) != nil || preview.Saved == "" || !strings.Contains(out, "docs://reference") || !strings.Contains(out, `"truncated":true`) || len(out) >= paths.Len() {
		t.Fatalf("missing recoverable resource summary: %.260s", out)
	}
	g.replies = append(g.replies, codeCall("return ("+preview.Saved+").value.text?.split(\"\\n\")[100]"), "done")
	if _, err := r.Run(t.Context(), "recover", emit); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(latestCodeOutput(g.requests[3]), "source-201.txt") || tools.executed != 1 {
		t.Fatal("lost or repeated resource read")
	}
}
