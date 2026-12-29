// Purpose: Verify drag-copy handles visible chat/input and takes precedence over app exit.
// Pattern: Virtual terminal integration tests.
// Usage: go test ./internal/tui/session -run TestTextSelection.
// Related: internal/tui/session/text_selection.go, internal/tui/selection/selection.go.
package session

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/gdamore/tcell/v3"
)

type clipboardScreen struct {
	tcell.Screen
	copied      string
	unsupported bool
}

func (s *clipboardScreen) HasClipboard() bool       { return !s.unsupported }
func (s *clipboardScreen) SetClipboard(body []byte) { s.copied = string(body) }
func TestTextSelectionCopyDoesNotExit(t *testing.T) {
	for _, key := range []*tcell.EventKey{
		tcell.NewEventKey(tcell.KeyCtrlC, "", 0),
		tcell.NewEventKey(tcell.KeyRune, "c", tcell.ModMeta),
		tcell.NewEventKey(tcell.KeyRune, "C", tcell.ModCtrl|tcell.ModShift),
		tcell.NewEventKey(tcell.KeyCtrlC, "", tcell.ModCtrl|tcell.ModShift),
		tcell.NewEventKey(tcell.KeyInsert, "", tcell.ModCtrl),
	} {
		a := screenFixture(t)
		screen := &clipboardScreen{Screen: a.screen}
		a.screen = screen
		a.chat.output.Append("한글 response", false)
		a.render()
		// Use explicit screen cells so the test exercises event routing, not viewport placement.
		screen.Put(0, 2, "한", tcell.StyleDefault)
		screen.Put(2, 2, "글", tcell.StyleDefault)
		screen.Put(4, 2, "!", tcell.StyleDefault)
		a.mouse(tcell.NewEventMouse(0, 2, tcell.Button1, 0))
		a.mouse(tcell.NewEventMouse(4, 2, tcell.Button1, 0))
		a.mouse(tcell.NewEventMouse(4, 2, tcell.ButtonNone, 0))
		if screen.copied != "한글!" {
			t.Fatal("release did not reach the terminal")
		}
		screen.copied = ""
		a.render()
		a.keyEvent(key)
		if a.exit || screen.copied != "한글!" {
			t.Fatalf("exit=%v copied=%q", a.exit, screen.copied)
		}
		if a.shortcuts()[0].Label != "복사" {
			t.Fatal("copy hint missing")
		}
		a.keyEvent(tcell.NewEventKey(tcell.KeyEscape, "", 0))
		a.keyEvent(tcell.NewEventKey(tcell.KeyCtrlC, "", 0))
		if !a.exit {
			t.Fatal("unselected Ctrl+C no longer exits")
		}
	}
}
func TestTextSelectionCopiesInputAndFreezesStreaming(t *testing.T) {
	a := screenFixture(t)
	a.compose.editor.Set("copy my input")
	a.render()
	row := a.inputRegion.y
	a.mouse(tcell.NewEventMouse(2, row, tcell.Button1, 0))
	a.mouse(tcell.NewEventMouse(14, row, tcell.Button1, 0))
	a.mouse(tcell.NewEventMouse(14, row, tcell.ButtonNone, 0))
	before := a.textSelection.Text()
	if !strings.Contains(before, "copy my input") {
		t.Fatalf("selection=%q", before)
	}
	a.chat.stream = "A new streamed response"
	a.render()
	if a.textSelection.Text() != before {
		t.Fatal("streaming altered copied text")
	}
	a.keyEvent(tcell.NewEventKey(tcell.KeyRune, "x", 0))
	if a.textSelection.Active() || a.compose.editor.String() != "copy my inputx" {
		t.Fatal("typing did not clear selection and edit input")
	}
}

func TestTextSelectionClearsOnViewChange(t *testing.T) {
	a := screenFixture(t)
	a.render()
	a.mouse(tcell.NewEventMouse(0, 2, tcell.Button1, 0))
	a.mouse(tcell.NewEventMouse(5, 2, tcell.Button1, 0))
	a.mouse(tcell.NewEventMouse(5, 2, tcell.ButtonNone, 0))
	a.page = "model"
	a.render()
	if a.textSelection.Active() {
		t.Fatal("selection overlays another view")
	}
}

func TestSelectionPublishesLatestDragWithoutWaitingForShortcut(t *testing.T) {
	a := screenFixture(t)
	writes := make(chan string, 3)
	ready := make(chan struct{})
	a.clipboard.write = func(ctx context.Context, text string) error {
		writes <- text
		select {
		case <-ready:
			return nil
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	a.compose.editor.Set("one two three")
	a.render()
	y := a.inputRegion.y
	drag(a, 2, y, 2, y)
	if a.clipboard.active != nil {
		t.Fatal("a click wrote to the clipboard")
	}
	drag(a, 2, y, 4, y)
	if got := <-writes; got != "one" {
		t.Fatal("first selection", got)
	}
	a.keyEvent(tcell.NewEventKey(tcell.KeyRune, "c", tcell.ModMeta))
	drag(a, 6, y, 8, y)
	drag(a, 10, y, 14, y)
	close(ready)
	a.receive(<-a.events)
	if got := <-writes; got != "three" {
		t.Fatal("queued selection", got)
	}
	a.receive(<-a.events)
	a.render()
	if !strings.Contains(screenLine(a.screen, 24-a.footerRows, 80), a.language.Text("Copied")) {
		t.Fatal("copy confirmation hidden behind selection")
	}
	a.keyEvent(tcell.NewEventKey(tcell.KeyEscape, "", 0))
	if a.textSelection.Active() || a.clipboard.feedback != "" {
		t.Fatal("stale selection")
	}
}

func TestSelectionFailureCanRetryAndDoesNotFollowAnotherView(t *testing.T) {
	a := screenFixture(t)
	a.screen = &clipboardScreen{Screen: a.screen, unsupported: true}
	a.clipboard.write = func(context.Context, string) error { return os.ErrPermission }
	a.compose.editor.Set("visible")
	a.render()
	drag(a, 2, a.inputRegion.y, 8, a.inputRegion.y)
	a.receive(<-a.events)
	if !strings.HasPrefix(a.clipboard.feedback, a.language.Text("Clipboard copy failed: ")) {
		t.Fatalf("missing error: %q", a.clipboard.feedback)
	}
	a.clipboard.write = func(context.Context, string) error { return errors.ErrUnsupported }
	a.keyEvent(tcell.NewEventKey(tcell.KeyCtrlC, "", 0))
	a.receive(<-a.events)
	if a.screen.(*clipboardScreen).copied != "visible" || a.clipboard.feedback != a.language.Text("Clipboard copy requested") {
		t.Fatal("terminal copy must not claim confirmed delivery")
	}
	a.clipboard.write = func(context.Context, string) error { return nil }
	a.keyEvent(tcell.NewEventKey(tcell.KeyCtrlC, "", 0))
	a.keyEvent(tcell.NewEventKey(tcell.KeyEscape, "", 0))
	a.receive(<-a.events)
	if a.exit || a.clipboard.feedback != "" {
		t.Fatal("late copy changed the new view")
	}
}
