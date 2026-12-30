// Purpose: Verify queued requests execute sequentially with complete conversation history and released references.
// Pattern: HTTP and session integration test.
// Usage: go test ./internal/tui/session -run TestPending.
// Related: internal/tui/session/pending.go, internal/tui/session/tasks.go.
package session

import (
	"fmt"
	"net/http"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/gdamore/tcell/v3"

	modelapi "github.com/keonho-kim/meca/internal/agent/model"
	requestinput "github.com/keonho-kim/meca/internal/commands/input"
)

// Block only the first answer and check the complete transcript delivered
// to each following model call, including edited or deleted queue entries.
func pendingConversation(t *testing.T, sequence []string) (*app, *atomic.Int32, chan struct{}) {
	t.Helper()
	a := fixture(t)
	started, release := make(chan struct{}), make(chan struct{})
	var requests atomic.Int32
	serveChat(t, a, "mock", func(w http.ResponseWriter, _ *http.Request, messages []modelapi.Message) {

		attempt := int(requests.Add(1))
		if attempt > len(sequence) {
			t.Error("unexpected generation beyond the queued requests")
			http.Error(w, "unexpected request", http.StatusBadRequest)
			return
		}
		var received []string
		for _, m := range messages {
			if m.Role == "user" {
				for _, text := range sequence {
					if strings.Contains(m.Content, text) {
						received = append(received, text)
						break
					}
				}
			}
		}
		if !slices.Equal(received, sequence[:attempt]) {
			t.Errorf("request %d history=%v; want %v", attempt, received, sequence[:attempt])
		}
		for previous := 1; previous < attempt; previous++ {
			found := false
			for _, m := range messages {
				found = found || m.Role == "assistant" && m.Content == fmt.Sprintf("answer %d", previous)
			}
			if !found {
				t.Errorf("request %d lost answer %d", attempt, previous)
			}
		}
		if attempt == 1 {
			close(started)
			select {
			case <-release:
			case <-a.ctx.Done():
				return
			}
		}
		answerChat(t, w, fmt.Sprintf("answer %d", attempt))
	})
	a.startRequest(requestinput.Capture(sequence[0], a.selectedPaths()))
	select {
	case <-started:
	case <-a.ctx.Done():
		t.Fatal(a.ctx.Err())
	}
	return a, &requests, release
}

func TestPendingRunsAfterCurrentAnswer(t *testing.T) {
	sequence := []string{"first request", "next request", ":q", "fourth request"}
	a, requests, release := pendingConversation(t, sequence)
	for _, text := range sequence[1:] {
		if text == ":q" {
			a.page, a.files.browser.Input = "files", true
		}
		a.compose.editor.Set(text)
		a.press(tcell.KeyTab)
		if a.files.fileSendConfirm {
			a.runes("y")
		}
	}
	if requests.Load() != 1 || !slices.Equal(queuedTexts(a.compose.queued.Messages), sequence[1:]) {
		t.Fatal("request started before completion")
	}
	retained := a.compose.queued.Messages
	a.compose.editor.Set("unsent draft")
	close(release)
	drainTask(t, a)
	if requests.Load() != int32(len(sequence)) || a.compose.queued.Messages != nil || a.compose.editor.String() != "unsent draft" {
		t.Fatal("deferred input order or draft lost")
	}
	for _, text := range retained {
		if text.Text != "" || text.Paths != nil {
			t.Fatal("completed queue retained request references")
		}
	}
	checkUserHistory(t, a, sequence)
}

func checkUserHistory(t *testing.T, a *app, sequence []string) {
	t.Helper()
	history, err := a.opts.Store.ContextMessages(a.ctx, a.opts.Session.ID, 0, 16*1024*1024, true, nil)
	if err != nil {
		t.Fatal(err)
	}
	var recorded []string
	for _, message := range history {
		if message.Role == "user" {
			recorded = append(recorded, message.Content)
		}
	}
	if !slices.Equal(recorded, sequence) {
		t.Fatalf("stored request order=%v; want %v", recorded, sequence)
	}
}

func TestPendingEditCompletionWaits(t *testing.T) {
	for _, tc := range []struct {
		name      string
		key       tcell.Key
		modifiers tcell.ModMask
		last      string
	}{
		{"save", tcell.KeyEnter, tcell.ModNone, "second queued revised"},
		{"cancel", tcell.KeyEscape, tcell.ModNone, "second queued"},
		{"delete", tcell.KeyBackspace, tcell.ModCtrl, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			want := []string{"current request", "first queued"}
			if tc.last != "" {
				want = append(want, tc.last)
			}
			a, calls, release := pendingConversation(t, want)
			for _, text := range []string{"first queued", "second queued"} {
				a.compose.editor.Set(text)
				a.press(tcell.KeyTab)
			}
			a.compose.editor.Set("unsent draft")
			a.compose.editor.MoveTo(3)
			pendingArrow(a, tcell.KeyLeft)
			a.runes(" revised")
			close(release)
			drainTask(t, a)
			if calls.Load() != 1 || a.compose.queued.Edit == nil || a.compose.editor.String() != "second queued revised" || len(a.compose.queued.Messages) != 2 {
				t.Fatal("task completion consumed queued input while it was being edited")
			}
			a.keyEvent(tcell.NewEventKey(tc.key, "", tc.modifiers))
			drainTask(t, a)
			checkUserHistory(t, a, want)
			if calls.Load() != int32(len(want)) || a.compose.queued.Messages != nil ||
				a.compose.queued.Edit != nil || a.compose.editor.String() != "unsent draft" || a.compose.editor.Cursor != 3 {
				t.Fatalf("model calls=%d, want %d, input=%q cursor=%d", calls.Load(), len(want), a.compose.editor.String(), a.compose.editor.Cursor)
			}
		})
	}
}
