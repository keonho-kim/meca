// Purpose: Verify a greeting completes in one model call through HTTP and persistent session state.
// Pattern: HTTP-to-session integration test.
// Usage: go test ./internal/tui/session -run TestGreetingNeedsOneCall.
// Related: internal/tui/session/tasks.go, internal/agent/run/run.go, internal/tui/session/tasks_test.go.
package session

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	modelapi "github.com/keonho-kim/meca/internal/agent/model"
	requestinput "github.com/keonho-kim/meca/internal/commands/input"
)

func TestGreetingNeedsOneCall(t *testing.T) {
	a := fixture(t)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	a.ctx = ctx
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		var request struct{ Messages []modelapi.Message }
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Error(err)
			return
		}
		reply := "Hello! How can I help?"
		w.Header().Set("Content-Type", "application/json")
		if err := json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": map[string]string{"content": reply}, "finish_reason": "stop"}}}); err != nil {
			t.Error(err)
		}
	}))
	t.Cleanup(server.Close)
	connectFixture(t, a, server.URL, "test-model")
	t.Cleanup(func() { cancel(); a.workers.Wait() })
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
