// Purpose: Verify tool transcripts show actual output once and redact literal values.
// Pattern: Terminal projection tests.
// Usage: go test ./internal/tui/session -run 'TestToolRecord|TestToolFailure'.
// Related: internal/tui/transcript/tools.go, internal/tui/session/events.go, internal/tui/session/history.go.
package session

import (
	"encoding/json"
	"strings"
	"testing"

	runrecord "github.com/keonho-kim/meca/internal/agent/record"
	toolapi "github.com/keonho-kim/meca/internal/agent/tool"
	"github.com/keonho-kim/meca/internal/tui/transcript"
)

func TestToolRecordLiveMatchesRestored(t *testing.T) {
	a := screenFixture(t)
	call := toolapi.Call{ID: "call", Name: "execute_command", Arguments: json.RawMessage(`{"command":"cat README.md"}`)}
	event := runrecord.Event{Kind: "tool_started", CallID: call.ID, Call: &call}
	a.receive(notice{Event: &event})
	if len(a.chat.output.Blocks) != 0 || !strings.Contains(activityTranscript(a), "명령 실행") {
		t.Fatal("start should only show pending call")
	}
	event.Kind, event.Text, event.Output = "tool_succeeded", "9 bytes read", json.RawMessage(`{"Stdout":"one\ntwo","ExitCode":0,"Status":"exited"}`)
	a.receive(notice{Event: &event})
	if a.status != "" || len(a.chat.output.Blocks) != 1 {
		t.Fatal("pending call was not replaced by one completion record")
	}
	expandVisibleDetails(t, a)
	live := a.chat.output.Blocks[0].Text
	for _, part := range []string{"cat README.md", "one", "two", "실행 성공"} {
		if !strings.Contains(live, part) {
			t.Fatalf("missing %q in %q", part, live)
		}
	}
	restored := (transcript.Formatter{Redact: a.opts.Vault.Redact}).Event(event)
	if len(restored) != 1 || restored[0].Text != live {
		t.Fatalf("restored record: %+v", restored)
	}
	a.receive(notice{Done: true})
	if len(a.chat.output.Blocks) != 1 {
		t.Fatal("completion state added transcript boilerplate")
	}
}

func TestToolFailureAndInterruptionHaveDetails(t *testing.T) {
	a := screenFixture(t)
	a.opts.Vault.Remember(`secret"key`)
	for _, kind := range []string{"tool_failed", "tool_interrupted"} {
		event := runrecord.Event{Kind: kind, CallID: "call", Text: "operation stopped", Call: &toolapi.Call{ID: "call", Name: "execute_command", Arguments: json.RawMessage(`{"command":"echo secret\"key"}`)}}
		text := (transcript.Formatter{Redact: a.opts.Vault.Redact}).ToolBlock(event, true).Text
		if !strings.Contains(text, "operation stopped") || strings.Contains(text, `secret"key`) || !strings.Contains(text, "[redacted]") {
			t.Fatalf("unsafe/missing failure record: %q", text)
		}
	}
	a.opts.Vault.Remember("provider-secret")
	event := runrecord.Event{Kind: "tool_failed", Text: "exit 1", Call: &toolapi.Call{Name: "execute_command", Arguments: json.RawMessage(`{}`)}, Output: json.RawMessage(`{"Stdout":"provider-secret\nkeep","Stderr":"error","ExitCode":1,"Status":"exited"}`)}
	text := (transcript.Formatter{Redact: a.opts.Vault.Redact}).ToolBlock(event, true).Text
	if strings.Contains(text, "provider-secret") || !strings.Contains(text, "[redacted]") || !strings.Contains(text, "표준 오류: error") || !strings.Contains(text, "실행 실패") || strings.Contains(text, "exit 1") {
		t.Fatalf("output/failure missing or unsafe: %q", text)
	}
}
