// Purpose: Verify a file request receives its project root and reaches automatic execution without AGENTS.md.
// Pattern: HTTP, filesystem and session integration test.
// Usage: go test ./internal/tui/session -run TestReadmeRequest.
// Related: internal/tui/session/tasks.go, internal/agent/context/request.go, internal/tools/local/instructions.go.
package session

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	modelapi "github.com/keonho-kim/meca/internal/agent/model"
	"github.com/keonho-kim/meca/internal/agent/modeltest"
	toolapi "github.com/keonho-kim/meca/internal/agent/tool"
	requestinput "github.com/keonho-kim/meca/internal/commands/input"
)

func TestReadmeRequestWithoutProjectInstructions(t *testing.T) {
	a := fixture(t)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	a.ctx = ctx
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var request struct {
			Messages []modelapi.Message
		}
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Error(err)
			return
		}
		if !strings.Contains(request.Messages[0].Content, fmt.Sprintf("%q", a.opts.Session.ProjectRoot)) {
			t.Error("tool path base missing from model context")
		}
		usedTool := false
		for _, message := range request.Messages {
			usedTool = usedTool || message.Role == "tool"
		}
		reply, toolName := "Created README.md", ""
		switch {
		case !usedTool:
			toolName = "write_file"
		}
		message := map[string]any{"content": reply}
		if toolName != "" {
			arguments := map[string]any{"path": "README.md", "content": "# Project\n"}
			encoded, err := json.Marshal(arguments)
			if err != nil {
				t.Error(err)
				return
			}
			message = map[string]any{"tool_calls": modeltest.ChatCalls([]toolapi.Call{{ID: fmt.Sprintf("call_%d", len(request.Messages)), Name: toolName, Arguments: encoded}})}
		}
		w.Header().Set("Content-Type", "application/json")
		if err := json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": message, "finish_reason": "stop"}}}); err != nil {
			t.Error(err)
		}
	}))
	t.Cleanup(server.Close)
	connectFixture(t, a, server.URL, "test-model")
	t.Cleanup(func() { cancel(); a.workers.Wait() })
	a.startRequest(requestinput.Capture("Create README.md in the current directory", a.selectedPaths()))
	drainTask(t, a)
	expandVisibleDetails(t, a)
	content, err := os.ReadFile(filepath.Join(a.opts.Session.ProjectRoot, "README.md"))
	if err != nil || string(content) != "# Project\n" || a.status != "" {
		t.Fatalf("content=%q status=%q err=%v", content, a.status, err)
	}
	visible := false
	for _, block := range a.chat.output.Blocks {
		if strings.Contains(block.Text, "+   1 | # Project") {
			visible = true
		}
	}
	if !visible {
		t.Fatal("created file body missing from transcript")
	}
	records, _, err := a.opts.Store.Timeline(ctx, a.opts.Session.ID, 0, 100)
	if err != nil {
		t.Fatal(err)
	}
	persisted := false
	for _, record := range records {
		if record.Event.Kind == "tool_succeeded" && record.Event.Call != nil && record.Event.Call.Name == "write_file" {
			persisted = strings.Contains(record.Event.ChangePreview, "+# Project")
		}
	}
	if !persisted {
		t.Fatal("applied body not retained for resume")
	}

}
