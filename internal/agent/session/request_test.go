// Purpose: Verify session continuity across file actions, image input and model changes.
// Pattern: Scripted model integration test over real file and persistence adapters.
// Usage: go test ./internal/agent/session -run "TestMainAgent|TestImage".
// Related: internal/agent/session/request.go, internal/storage/sqlite/store.go, internal/tools/local/executor.go.
package session_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	modelapi "github.com/keonho-kim/meca/internal/agent/model"
	"github.com/keonho-kim/meca/internal/agent/modeltest"
	"github.com/keonho-kim/meca/internal/agent/prompt"
	runrecord "github.com/keonho-kim/meca/internal/agent/record"
	"github.com/keonho-kim/meca/internal/agent/session"
	toolapi "github.com/keonho-kim/meca/internal/agent/tool"
	"github.com/keonho-kim/meca/internal/commands/agentrequest"
	"github.com/keonho-kim/meca/internal/config"
	"github.com/keonho-kim/meca/internal/config/credentials"
	"github.com/keonho-kim/meca/internal/provider/connection"
	"github.com/keonho-kim/meca/internal/storage/sqlite"
	"github.com/keonho-kim/meca/internal/storage/sqlite/sqlitetest"
	"github.com/keonho-kim/meca/internal/tools/local"
)

func projectSession(t *testing.T, project string) (*sqlite.Store, *local.Executor) {
	t.Helper()
	store := sqlitetest.NewStore(t, filepath.Join(t.TempDir(), "sessions"), project)
	tools, err := local.NewExecutor(project, t.TempDir(), t.TempDir(), func(s string) string { return s }, local.Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := tools.Close(); err != nil {
			t.Error(err)
		}
	})
	return store, tools
}

func TestMainAgentExecutesFollowUpDirectly(t *testing.T) {
	ctx := context.Background()
	project := t.TempDir()
	if err := os.WriteFile(filepath.Join(project, "AGENTS.md"), []byte("PROJECT_INSTRUCTION"), 0600); err != nil {
		t.Fatal(err)
	}
	cfg := config.Defaults()
	cfg.Agent.Temperature, cfg.Agent.MaxOutputTokens = 0.73, 1234
	on, thinking := true, false
	cfg.Thinking = &on
	selected := connection.Selection{Model: "selected-model", Connection: connection.Connection{ID: "selected-provider"}, Thinking: &thinking, ThinkingSupported: true, Details: &connection.ModelInfo{ContextWindow: 131072}}
	vault := &credentials.Vault{State: t.TempDir()}
	store, tools := projectSession(t, project)
	templates := prompt.Defaults()
	templates.System += "\nCUSTOM_SYSTEM_RULE"
	step := 0
	g := modeltest.Generator(func(_ context.Context, request modelapi.Request, emit func(modelapi.Event) error) error {
		if len(request.Tools) != 1 || request.Tools[0].Name != "codemode" {
			t.Fatalf("missing code tool: %+v", request.Tools)
		}
		if !strings.Contains(request.Messages[0].Content, "CUSTOM_SYSTEM_RULE") || !strings.Contains(request.Messages[0].Content, "PROJECT_INSTRUCTION") {
			t.Fatal("main agent lost custom system or project instructions")
		}
		if request.Temperature == nil || *request.Temperature != 0.73 {
			t.Fatal("shared request factory lost configured temperature")
		}
		if request.ModelID != "selected-model" || request.MaxOutput != 1234 || request.Thinking == nil || *request.Thinking {
			t.Fatal("shared request factory lost selected model, output budget or Thinking OFF")
		}
		step++
		if step == 2 || step == 4 {
			return emit(modelapi.Event{Delta: "변경했습니다.", Done: true})
		}
		code := `return await tools.io({action:"write",path:"note.txt",content:"one\n"})`
		if step == 3 {
			var history strings.Builder
			for _, message := range request.Messages {
				history.WriteString(message.Content)
			}
			if !strings.Contains(history.String(), "Create note.txt") || !strings.Contains(history.String(), "Update note.txt") {
				t.Fatal("follow-up lost prior or current user request")
			}
			if !strings.Contains(history.String(), "one") {
				t.Fatal("follow-up lost the current file observation")
			}
			code = `return await tools.io({action:"patch",path:"note.txt",diff:"@@\n-one\n+two"})`
		}
		body, err := json.Marshal(map[string]string{"code": code})
		if err != nil {
			return err
		}
		return emit(modelapi.Event{Calls: []toolapi.Call{{ID: "note-call", Name: "codemode", Arguments: body}}, Done: true})
	})
	for _, text := range []string{"Create note.txt", "Update note.txt from one to two"} {
		thinking = false
		request := agentrequest.New(agentrequest.Options{Runtime: agentrequest.Runtime{Config: cfg, Selection: selected, Session: store.Session(), Tools: tools, Store: store, Vault: vault, LoadPrompts: func() (prompt.Templates, error) { return templates, nil }}, Text: text, Generator: g})
		thinking = true // Mutating the selection after submission must not alter the running request.
		if request.ContextWindow != 131072 || request.Runner.ProjectRoot != store.Session().ProjectRoot {
			t.Fatal("shared request factory lost serving limits or the selected session root")
		}
		result, err := session.Execute(ctx, request,

			func(runrecord.Event) error { return nil })
		if err != nil || result.Status != runrecord.Answered {
			t.Fatalf("direct execution failed: %+v %v", result, err)
		}
	}
	content, err := os.ReadFile(filepath.Join(project, "note.txt"))
	if err != nil || string(content) != "two\n" || step != 4 {
		t.Fatalf("content=%q calls=%d error=%v", content, step, err)
	}
	messages, err := store.ContextMessages(ctx, store.Session().ID, 0, 16*1024*1024, true, nil)
	if err != nil || len(messages) != 8 {
		t.Fatalf("single conversation history: messages=%d error=%v", len(messages), err)
	}
}

func TestImageMainLoopAndTextModelSwitch(t *testing.T) {
	for _, reject := range []bool{false, true} {
		t.Run(fmt.Sprint("reject=", reject), func(t *testing.T) { runImageSession(t, reject) })
	}
}

func runImageSession(t *testing.T, reject bool) {
	ctx, project := context.Background(), t.TempDir()
	var imageBytes bytes.Buffer
	if err := png.Encode(&imageBytes, image.NewGray(image.Rect(0, 0, 10, 12))); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(project, "shot.png"), imageBytes.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	store, tools := projectSession(t, project)
	selected := connection.Selection{Model: "vision", Connection: connection.Connection{ID: "provider"}, Details: &connection.ModelInfo{ID: "vision", ImageInput: connection.DeclaredImageInput(true, "test")}}
	step := 0
	generator := modeltest.Generator(func(_ context.Context, request modelapi.Request, emit func(modelapi.Event) error) error {
		step++
		imageTool := false
		for _, d := range request.Tools {
			imageTool = imageTool || d.Name == "codemode" && strings.Contains(d.Description, `action:"image"`)
		}
		if imageTool != (request.ModelID == "vision" && (!reject || step < 3)) {
			t.Fatal("incorrect dynamic image tool selection")
		}
		if step == 1 {
			return emit(modelapi.Event{Done: true, Calls: modeltest.Calls([]toolapi.Call{{ID: "read", Name: "view_image", Arguments: json.RawMessage(`{"path":"shot.png"}`)}})})
		}
		found := false
		for _, m := range request.Messages {
			found = found || len(m.Images) > 0
		}
		if found != (request.ModelID == "vision" && (!reject || step < 3)) {
			t.Fatal("image context lost or sent to text model")
		}
		if reject && step == 2 {
			return &modelapi.ImageInputError{}
		}
		return emit(modelapi.Event{Done: true, Delta: "Completed"})
	})
	for _, model := range []string{"vision", "text"} {
		selected.Model = model
		selected.Details.ID = model
		selected.Details.ImageInput = connection.DeclaredImageInput(model == "vision", "test")
		cfg := config.Defaults()
		req := agentrequest.New(agentrequest.Options{Runtime: agentrequest.Runtime{Config: cfg, Selection: selected, Session: store.Session(), Tools: tools, Store: store, Vault: &credentials.Vault{State: t.TempDir()}, LoadPrompts: func() (prompt.Templates, error) { return prompt.Defaults(), nil }}, Text: "Inspect image", Generator: generator})
		_, err := session.Execute(ctx, req,

			func(event runrecord.Event) error {
				if event.Checkpoint != nil && event.Checkpoint.ChangeRevision != 0 {
					t.Fatal("image read counted as mutation")
				}
				return nil
			})
		if err != nil {
			t.Fatal(err)
		}
	}
	expected := 3
	if reject {
		expected = 4
	}
	if step != expected {
		t.Fatalf("unexpected loop count: %d", step)
	}
}
