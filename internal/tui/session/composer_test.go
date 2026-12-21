// Purpose: Verify a fixed bottom composer, transient stop notices and Shift+Enter input.
// Pattern: Terminal lifecycle regression tests.
// Usage: go test ./internal/tui/session -run TestFixedComposer.
// Related: internal/tui/session/render_chat.go, internal/tui/session/keys.go.
package session

import (
	"context"
	"strings"
	"testing"

	"github.com/gdamore/tcell/v3"

	runrecord "github.com/keonho-kim/meca/internal/agent/record"
)

func TestFixedComposerAndStopNotice(t *testing.T) {
	a := screenFixture(t)
	a.compose.editor.Set("draft")
	inputRow := -1
	for _, response := range []string{"", "working", strings.Repeat("response\n", 40)} {
		a.receive(notice{Event: &runrecord.Event{Kind: "stream", Text: response}})
		a.render()
		if inputRow < 0 {
			inputRow = a.inputRegion.y
		}
		if a.inputRegion.y != inputRow || strings.TrimSpace(screenLine(a.screen, inputRow, 80)) != "> draft" {
			t.Fatal("composer moved with transcript")
		}
	}
	_, cancel := context.WithCancel(a.ctx)
	defer cancel()
	a.work.state, a.work.cancel = workerAgent, cancel
	a.keyEvent(tcell.NewEventKey(tcell.KeyEscape, "", 0))
	a.receive(notice{Done: true, Err: context.Canceled})
	a.render()
	if !strings.Contains(screenLine(a.screen, a.inputRegion.y-1, 80), "중지했습니다") {
		t.Fatal("stop notice not above input")
	}
	a.keyEvent(tcell.NewEventKey(tcell.KeyCtrlU, "", 0))
	typeInput(a, "!model")
	a.keyEvent(tcell.NewEventKey(tcell.KeyEnter, "", 0))
	a.render()
	for y := 0; y < 24; y++ {
		if strings.Contains(screenLine(a.screen, y, 80), "중지했습니다") {
			t.Fatal("stop notice followed menu")
		}
	}
	a.keyEvent(tcell.NewEventKey(tcell.KeyEscape, "", 0))
	a.render()
	if strings.Contains(screenLine(a.screen, a.inputRegion.y-1, 80), "중지했습니다") {
		t.Fatal("stop notice reappeared")
	}
}

func TestFixedComposerShiftEnter(t *testing.T) {
	a := screenFixture(t)
	typeInput(a, "!quit")
	a.keyEvent(tcell.NewEventKey(tcell.KeyEnter, "", tcell.ModShift))
	if a.exit || a.compose.editor.String() != "!quit\n" {
		t.Fatal("Shift+Enter executed command")
	}
	a.render()
	if strings.TrimSpace(screenLine(a.screen, a.inputRegion.y, 80)) != "> !quit" {
		t.Fatal("multiline composer did not grow upward")
	}
}

func TestClearFocusedFieldAndEditDraft(t *testing.T) {
	a := screenFixture(t)
	a.compose.editor.Set("초안")
	a.page = "mcp"
	a.mcp.edit("서버")
	clearAtMiddle := func() {
		a.keyEvent(tcell.NewEventKey(tcell.KeyLeft, "", 0))
		a.keyEvent(tcell.NewEventKey(tcell.KeyCtrlU, "", 0))
	}
	clearAtMiddle()
	if a.mcp.editor.String() != "" || a.compose.editor.String() != "초안" {
		t.Fatal("Ctrl+U should clear only the focused setting")
	}
	a.keyEvent(tcell.NewEventKey(tcell.KeyEscape, "", 0))
	a.page = "chat"
	clearAtMiddle()
	if got := a.compose.editor.String(); got != "안" {
		t.Fatalf("draft after Ctrl+U = %q, want the text after the cursor", got)
	}
}
