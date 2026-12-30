// Purpose: Verify a file request receives its project root and reaches automatic execution without AGENTS.md.
// Pattern: HTTP, filesystem and session integration test.
// Usage: go test ./internal/tui/session -run TestReadmeRequest.
// Related: internal/tui/session/tasks.go, internal/agent/context/request.go, internal/tools/local/instructions.go.
package session

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	modelapi "github.com/keonho-kim/meca/internal/agent/model"
	"github.com/keonho-kim/meca/internal/agent/modeltest"
	toolapi "github.com/keonho-kim/meca/internal/agent/tool"
	requestinput "github.com/keonho-kim/meca/internal/commands/input"
)

func TestReadmeRequestWithoutProjectInstructions(t *testing.T) {
	a := fixture(t)
	serveChat(t, a, "test-model", func(w http.ResponseWriter, _ *http.Request, messages []modelapi.Message) {

		if !strings.Contains(messages[0].Content, fmt.Sprintf("%q", a.opts.Session.ProjectRoot)) {
			t.Error("tool path base missing from model context")
		}
		usedTool := false
		for _, message := range messages {
			usedTool = usedTool || message.Role == "tool"
		}
		if usedTool {
			answerChat(t, w, "Created README.md")
			return
		}
		arguments := map[string]any{"path": "README.md", "content": "# Project\n"}
		encoded, err := json.Marshal(arguments)
		if err != nil {
			t.Error(err)
			return
		}
		message := map[string]any{"tool_calls": modeltest.ChatCalls([]toolapi.Call{{ID: fmt.Sprintf("call_%d", len(messages)), Name: "write_file", Arguments: encoded}})}
		w.Header().Set("Content-Type", "application/json")
		if err := json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": message, "finish_reason": "stop"}}}); err != nil {
			t.Error(err)
		}
	})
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
	records, _, err := a.opts.Store.Timeline(a.ctx, a.opts.Session.ID, 0, 100)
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
