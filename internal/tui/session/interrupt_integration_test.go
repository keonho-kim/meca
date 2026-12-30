// Purpose: Verify interrupted output stays visible while resumed requests exclude unfinished thinking.
// Pattern: HTTP and session integration test.
// Usage: go test ./internal/tui/session -run TestEscapeRetainsStreamForNextRequest.
// Related: internal/tui/session/tasks.go, internal/tui/session/activity.go.
package session

import (
	"fmt"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/gdamore/tcell/v3"

	modelapi "github.com/keonho-kim/meca/internal/agent/model"
	requestinput "github.com/keonho-kim/meca/internal/commands/input"
	"github.com/keonho-kim/meca/internal/tui/viewport"
)

func TestEscapeRetainsStreamForNextRequest(t *testing.T) {
	for _, answer := range []bool{false, true} {
		t.Run(fmt.Sprintf("answer=%t", answer), func(t *testing.T) { checkInterruptedContext(t, answer, false) })
	}
}

func TestSteerInterruptsLiveStreamWithoutEndingTask(t *testing.T) {
	checkInterruptedContext(t, true, true)
}

func checkInterruptedContext(t *testing.T, answer, steer bool) {
	a := fixture(t)
	var requests atomic.Int32
	var continued atomic.Bool
	serveChat(t, a, "mock", func(w http.ResponseWriter, r *http.Request, messages []modelapi.Message) {

		attempt := requests.Add(1)
		if attempt > 1 {
			for _, m := range messages {
				if strings.Contains(m.Content+m.Reasoning, "partial thinking") || m.Role == "assistant" && strings.Contains(m.Content, "partial answer") {
					t.Error("unfinished thinking or a completed-looking draft replayed")
				}
			}
		}
		if attempt <= 3 {
			w.Header().Set("Content-Type", "text/event-stream")
			content := ""
			if answer {
				content = "partial answer"
			}
			fmt.Fprintf(w, "data: {\"choices\":[{\"delta\":{\"reasoning\":\"partial thinking\",\"content\":%q}}]}\n\n", content)
			w.(http.Flusher).Flush()
			select {
			case <-r.Context().Done():
			case <-a.ctx.Done():
			}
			return
		}
		var turns []string
		for _, m := range messages {
			if m.Role == "user" {
				turns = append(turns, m.Content)
			}
		}
		history := strings.Join(turns, "\n")
		continued.Store(strings.Contains(history, "first request") && strings.Contains(history, "continue now") &&
			(!answer || strings.Contains(history, "partial answer")))
		if steer {
			for _, part := range []string{"first request", "partial answer", "continue first", "partial answer", "continue second", "partial answer", "continue now"} {
				_, rest, found := strings.Cut(history, part)
				if !found {
					t.Errorf("missing or out of order in next model request: %q", part)
					break
				}
				history = rest
			}
		}
		answerChat(t, w, "continued answer")
	})
	inputs := []string{"first request", "continue first", "continue second", "continue now"}
	for i, input := range inputs[:3] {
		if !steer || i == 0 {
			a.startRequest(requestinput.Capture(input, a.selectedPaths()))
		}
		for len(a.compose.steeringDrafts) != 0 || !strings.Contains(a.chat.thinking, "partial thinking") {
			select {
			case n := <-a.events:
				a.receive(n)
				if n.Done {
					t.Fatalf("ended before stream: %v", n.Err)
				}
			case <-a.ctx.Done():
				t.Fatal(a.ctx.Err())
			}
		}
		if steer {
			a.compose.editor.Set(inputs[i+1])
			a.press(tcell.KeyEnter)
			continue
		}
		a.press(tcell.KeyEscape)
		for a.work.state.active() {
			select {
			case n := <-a.events:
				a.receive(n)
			case <-a.ctx.Done():
				t.Fatal(a.ctx.Err())
			}
		}
	}
	if a.exit || a.ctx.Err() != nil {
		t.Fatal("Esc closed session")
	}
	if !steer {
		a.startRequest(requestinput.Capture("continue now", a.selectedPaths()))
	}
	drainTask(t, a)
	if !continued.Load() || requests.Load() != 4 {
		t.Fatalf("context lost or request replayed: %d requests", requests.Load())
	}
	checkInterruptedArchive(t, a, answer)
}

func checkInterruptedArchive(t *testing.T, a *app, answer bool) {
	t.Helper()
	records, _, err := a.opts.Store.Timeline(a.ctx, a.opts.Session.ID, 0, 100)
	if err != nil {
		t.Fatal(err)
	}
	thoughts, drafts := 0, 0
	for _, record := range records {
		if record.Kind == "event" && record.Event.Thinking == "partial thinking" {
			thoughts++
		}
		if record.Kind == "message" && record.Message.Content == "partial answer" {
			if !record.Message.Incomplete {
				t.Fatal("draft stored as completed")
			}
			drafts++
		}
	}
	wantDrafts := 0
	if answer {
		wantDrafts = 3
	}
	if thoughts != 3 || drafts != wantDrafts {
		t.Fatalf("archive lost: thoughts=%d drafts=%d", thoughts, drafts)
	}
	for _, restore := range []bool{false, true} {
		if restore {
			a.chat.output = viewport.View{Follow: true}
			a.chat.historyCursor = 0
			if err := a.loadHistory(); err != nil {
				t.Fatal(err)
			}
		}
		thoughts, drafts = 0, 0
		for _, block := range a.chat.output.Blocks {
			if block.Thinking && strings.Contains(block.Text, "partial thinking") {
				thoughts++
			}
			if !block.Thinking && strings.Contains(block.Text, "partial answer") {
				drafts++
			}
		}
		if thoughts != 3 || drafts != wantDrafts {
			t.Fatalf("visible output lost (restore=%t): thoughts=%d drafts=%d", restore, thoughts, drafts)
		}
	}
}
