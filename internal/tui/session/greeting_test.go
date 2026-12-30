// Purpose: Verify a greeting completes in one model call through HTTP and persistent session state.
// Pattern: HTTP-to-session integration test.
// Usage: go test ./internal/tui/session -run TestGreetingNeedsOneCall.
// Related: internal/tui/session/tasks.go, internal/agent/run/run.go, internal/tui/session/tasks_test.go.
package session

import (
	"net/http"
	"strings"
	"sync/atomic"
	"testing"

	modelapi "github.com/keonho-kim/meca/internal/agent/model"
	requestinput "github.com/keonho-kim/meca/internal/commands/input"
)

func TestGreetingNeedsOneCall(t *testing.T) {
	a := fixture(t)
	var calls atomic.Int32
	serveChat(t, a, "test-model", func(w http.ResponseWriter, _ *http.Request, _ []modelapi.Message) {
		calls.Add(1)
		answerChat(t, w, "Hello! How can I help?")
	})
	a.startRequest(requestinput.Capture("Hello", a.selectedPaths()))
	drainTask(t, a)
	var output strings.Builder
	for _, block := range a.chat.output.Blocks {
		output.WriteString(block.Text)
	}
	if calls.Load() != 1 || a.status != "" || strings.Count(output.String(), "Hello! How can I help?") != 1 {
		t.Fatalf("status=%q output=%q", a.status, output.String())
	}
}
