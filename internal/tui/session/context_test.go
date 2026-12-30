// Purpose: Verify saved conversation remains in actual model requests and newest questions are distinct.
// Pattern: HTTP/SQLite integration tests.
// Usage: go test ./internal/tui/session -run TestConversationContext.
// Related: internal/tui/session/tasks.go, internal/agent/run/context.go, internal/storage/sqlite/messages.go.
package session

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"

	modelapi "github.com/keonho-kim/meca/internal/agent/model"
	runrecord "github.com/keonho-kim/meca/internal/agent/record"
	toolapi "github.com/keonho-kim/meca/internal/agent/tool"
	requestinput "github.com/keonho-kim/meca/internal/commands/input"
)

func TestConversationContextIncludesAllBeforeCompaction(t *testing.T) {
	a := fixture(t)
	long := strings.Repeat("long history ", 500) + "old detail preserved"
	for i := 0; i < 1002; i++ {
		message := modelapi.Message{Role: "user", Content: fmt.Sprintf("earlier-%d", i)}
		if i == 0 {
			message.Content = long
		}
		if err := a.opts.Store.Commit(a.ctx, a.opts.Session.ID, []runrecord.Entry{{Message: &message}}); err != nil {
			t.Fatal(err)
		}
	}
	call := toolapi.Call{ID: "earlier-call", Name: "execute_command", Arguments: json.RawMessage(`{"command":"cat README.md"}`)}
	for _, message := range []modelapi.Message{{Role: "assistant", Calls: []toolapi.Call{call}}, {Role: "tool", ToolCallID: call.ID, ToolName: call.Name, Content: `{"content":"exact runtime output"}`}} {
		if err := a.opts.Store.Commit(a.ctx, a.opts.Session.ID, []runrecord.Entry{{Message: &message}}); err != nil {
			t.Fatal(err)
		}
	}
	if err := a.restore(); err != nil {
		t.Fatal(err)
	}
	var calls atomic.Int32
	serveChat(t, a, "context-model", func(w http.ResponseWriter, _ *http.Request, messages []modelapi.Message) {

		call := calls.Add(1)
		newest := "new question"
		if call == 2 {
			newest = "different question"
		}
		oldFound, newFound, previousAnswer, toolOutput := false, false, false, false
		for _, message := range messages {

			if strings.Contains(message.Content, "exact runtime output") && message.ToolCallID == "earlier-call" {
				toolOutput = true
			}
			if message.Role == "user" && message.Content == long {
				oldFound = true
			}
			if message.Role == "user" && message.Content == newest {
				newFound = true
			}
			if message.Role == "assistant" && message.Content == "new answer" {
				previousAnswer = true
			}
		}
		if !oldFound || !newFound || !toolOutput || len(messages) < 1006 {
			t.Errorf("conversation omitted: old=%t new=%t messages=%d", oldFound, newFound, len(messages))
		}
		if call == 2 && !previousAnswer {
			t.Error("previous response missing from next request")
		}
		reply := "new answer"
		if call == 2 {
			reply = "different answer"
		}
		answerChat(t, w, reply)
	})
	for _, question := range []string{"new question", "different question"} {
		a.chat.stream, a.chat.thinking = "stale answer", "stale thinking"
		a.startRequest(requestinput.Capture(question, a.selectedPaths()))
		if a.chat.stream != "" || a.chat.thinking != "" {
			t.Fatal("previous response retained on new task")
		}
		drainTask(t, a)
	}
	if calls.Load() != 2 {
		t.Fatalf("requests=%d", calls.Load())
	}
}
