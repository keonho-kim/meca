// Purpose: Verify conversation ordering with an independently fixed bottom editor.
// Pattern: Terminal behavior tests.
// Usage: go test ./internal/tui/session -run 'TestConversation|TestTranscript'.
// Related: internal/tui/session/render.go, internal/tui/session/history.go, internal/tui/session/events.go.
package session

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/gdamore/tcell/v3"

	modelapi "github.com/keonho-kim/meca/internal/agent/model"
	runrecord "github.com/keonho-kim/meca/internal/agent/record"
	toolapi "github.com/keonho-kim/meca/internal/agent/tool"
	"github.com/keonho-kim/meca/internal/tui/transcript"
)

func TestConversationEditorStaysAtBottom(t *testing.T) {
	a := fixture(t)
	for _, text := range []string{"first question", "second question"} {
		for _, block := range (transcript.Formatter{Redact: a.opts.Vault.Redact}).Message(modelapi.Message{Role: "user", Content: text}) {
			a.chat.output.Append(block.Text, block.Thinking)
		}
		a.receive(notice{Event: &runrecord.Event{Kind: "response", Text: "answer to " + text}})
		a.receive(notice{Done: true})
	}
	a.connection.selection.Model = "chosen"
	a.compose.editor.Set("next draft")
	a.render()
	var rows []string
	for y := 0; y < 24; y++ {
		rows = append(rows, strings.TrimSpace(screenLine(a.screen, y, 80)))
	}
	want := []string{"입력 0 · 출력 0", "> first question", "", "에이전트", "answer to first question", "", "", "> second question", "", "에이전트", "answer to second question", "", ""}
	for y, text := range want {
		if y == 0 {
			if !strings.HasPrefix(rows[y], "상태 대기") || !strings.HasSuffix(rows[y], text) {
				t.Fatal("header not split across row")
			}
			continue
		}
		if rows[y] != text {
			t.Fatalf("row %d = %q; want %q\n%s", y, rows[y], text, strings.Join(rows, "\n"))
		}
	}
	if rows[a.inputRegion.y] != "> next draft" {
		t.Fatal("composer not above model footer")
	}
	if strings.Contains(strings.Join(rows, "\n"), "Model answer") {
		t.Fatal("completion boilerplate displayed")
	}
}

func TestTranscriptAnsweredCheckpointHidden(t *testing.T) {
	a := fixture(t)
	event := runrecord.Event{Checkpoint: &runrecord.Checkpoint{Status: runrecord.Answered, Phase: "finished"}}
	if blocks := (transcript.Formatter{Redact: a.opts.Vault.Redact}).Event(event); len(blocks) != 0 {
		t.Fatalf("completion boilerplate restored: %+v", blocks)
	}
}

func TestConversationHintsScrollAndResize(t *testing.T) {
	a := fixture(t)
	a.chat.output.Append(strings.Repeat("history\n", 40)+"latest answer", false)
	typeInput(a, "!")
	a.screen.SetSize(32, 12)
	a.render()
	inputRow := -1
	for y := 0; y < 12; y++ {
		if strings.TrimSpace(screenLine(a.screen, y, 32)) == "> !" {
			inputRow = y
		}
	}
	if inputRow < 1 || !strings.Contains(screenLine(a.screen, max(1, inputRow-len(a.compose.commandHints)), 32), "!model") {
		t.Fatal("editor and candidates not visible below token usage")
	}
	a.press(tcell.KeyEscape)
	a.compose.editor.Set("line one\nline two")
	a.render()
	if strings.TrimSpace(screenLine(a.screen, a.inputRegion.y+len(a.inputRegion.window.Rows)-1, 32)) != "line two" {
		t.Fatal("multiline editor not at conversation end")
	}
	a.press(tcell.KeyPgUp)
	if a.chat.output.Follow {
		t.Fatal("PageUp did not leave follow mode")
	}
	id, row := a.chat.output.AnchorID, a.chat.output.AnchorRow
	a.receive(notice{Event: &runrecord.Event{Kind: "stream", Text: "streamed answer", Thinking: "inspect"}})
	a.screen.SetSize(40, 16)
	a.render()
	if a.chat.output.Follow || a.chat.output.AnchorID != id || a.chat.output.AnchorRow != row || a.compose.editor.String() != "line one\nline two" {
		t.Fatal("stream or resize reset reading position/draft")
	}
	a.press(tcell.KeyPgDn)
	a.render()
	if !a.chat.output.Follow {
		t.Fatal("PageDown did not return to latest output")
	}
}

func TestConversationResumesToolTurns(t *testing.T) {
	a := fixture(t)
	if err := a.opts.Store.Commit(a.ctx, a.opts.Session.ID, []runrecord.Entry{{Message: &modelapi.Message{Role: "user", Content: "inspect file"}}}); err != nil {
		t.Fatal(err)
	}
	if err := a.opts.Store.RecordEvent(a.ctx, a.opts.Session.ID, runrecord.Event{Kind: "tool_succeeded", CallID: "call", Call: &toolapi.Call{ID: "call", Name: "execute_command", Arguments: json.RawMessage(`{"command":"cat README.md"}`)}, Output: json.RawMessage(`{"Stdout":"file inspected","ExitCode":0,"Status":"exited"}`)}); err != nil {
		t.Fatal(err)
	}
	if err := a.opts.Store.Commit(a.ctx, a.opts.Session.ID, []runrecord.Entry{{Message: &modelapi.Message{Role: "assistant", Content: "file inspected"}}}); err != nil {
		t.Fatal(err)
	}
	if err := a.loadHistory(); err != nil {
		t.Fatal(err)
	}
	expandVisibleDetails(t, a)
	for y, text := range []string{"입력 0 · 출력 0", "> inspect file", "", "에이전트", "", "명령 실행", "", "명령: cat README.md", "", "결과", "표준 출력: file inspected", "실행 성공", "", "file inspected", "", ""} {
		if y == 0 {
			got := screenLine(a.screen, 0, 80)
			if !strings.HasPrefix(got, "상태 대기") || !strings.HasSuffix(got, text) {
				t.Fatal(got)
			}
			continue
		}
		if got := strings.TrimSpace(screenLine(a.screen, y, 80)); got != text {
			t.Fatalf("restored row %d=%q; want %q", y, got, text)
		}
	}
	if strings.TrimSpace(screenLine(a.screen, a.inputRegion.y, 80)) != ">" {
		t.Fatal("restored composer not fixed")
	}
}
