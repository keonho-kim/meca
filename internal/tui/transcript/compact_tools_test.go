// Purpose: Verify compact tool summaries and preparation failures.
// Pattern: Feature-level behavior tests.
// Usage: go test ./internal/tui/transcript.
// Related: internal/tui/transcript/tools.go, internal/tui/transcript/tool_summary.go, internal/tui/transcript/events.go.
package transcript

import (
	"strings"
	"testing"

	runrecord "github.com/keonho-kim/meca/internal/agent/record"
	"github.com/keonho-kim/meca/internal/agent/tool"
)

func TestCompactToolShellRead(t *testing.T) {
	f := Formatter{Redact: func(s string) string { return s }}
	event := runrecord.Event{Kind: "tool_succeeded", Call: &tool.Call{Name: "execute_command", Arguments: []byte(`{"command":"cat a"}`)}, Output: []byte(`{"Stdout":"hello","ExitCode":0,"Status":"exited","Truncated":true}`)}
	shown := f.ToolBlock(event, true).Text
	if !strings.Contains(shown, "hello") || !strings.Contains(shown, "일부") {
		t.Fatal(shown)
	}
}
func TestCompactToolWrite(t *testing.T) {
	f := Formatter{Redact: func(s string) string { return s }}
	shown := f.ToolBlock(runrecord.Event{Kind: "tool_succeeded", Text: "Completed", Call: &tool.Call{Name: "write_file", Arguments: []byte(`{"path":"a","content":"large source body"}`)}, Output: []byte(`{"path":"a","changed":true}`), ChangePreview: "--- /dev/null\n+++ a\n@@ -0,0 +1,1 @@\n+large source body\n"}, true).Text
	if strings.Count(shown, "large source body") != 1 || !strings.Contains(shown, "파일 저장 완료") {
		t.Fatal(shown)
	}
}

func TestToolSummaryFailures(t *testing.T) {
	f := Formatter{Redact: func(s string) string { return strings.ReplaceAll(s, "secret-value", "[redacted]") }}
	skipped := runrecord.Event{Kind: "tool_skipped", Call: &tool.Call{Name: "execute_command", Arguments: []byte(`{"command":"pwd"}`)}, Output: []byte(`{"executed":false,"status":"skipped"}`)}
	if summary := f.Event(skipped)[0].Summary; !strings.Contains(summary, "건너뜀") {
		t.Fatal(summary)
	}
	for _, kind := range []string{"tool_failed", "tool_interrupted"} {
		event := runrecord.Event{Kind: kind, Text: "target changed: secret-value", Call: &tool.Call{Name: "edit_file", Arguments: []byte(`{"path":"a.txt"}`)}, Output: []byte(`{"changed":false}`)}
		block := f.Event(event)[0]
		if !strings.Contains(block.Summary, "target changed") || strings.Contains(block.Summary, "secret-value") || !strings.Contains(block.Summary, "접힘") || strings.Contains(block.Summary, "변경 없음") {
			t.Fatalf("misleading collapsed failure: %q", block.Summary)
		}
	}
}

func TestPreparationFailureAppearsOnce(t *testing.T) {
	e := runrecord.Event{Kind: "tool_failed", Call: &tool.Call{Name: "execute_command", Arguments: []byte(`{"command":"bad command"}`)}, Text: "The command was not started", Output: []byte(`{"executed":false,"failure":{"code":"invalid_argument"}}`)}
	shown := (Formatter{Redact: func(s string) string { return s }}).ToolBlock(e, true).Text
	if strings.Count(shown, e.Text) != 1 {
		t.Fatal(shown)
	}
}
