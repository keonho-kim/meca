// Purpose: Resume durable dependencies while keeping new direction local to the selected task.
// Pattern: Real SQLite ledger and a worker stopped before generation.
// Usage: Run go test ./internal/commands/teamrequest -run TestResumeSavedChain.
// Related: internal/commands/teamrequest/resume.go, internal/storage/sqlite/task_lifecycle.go.
package teamrequest

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/keonho-kim/meca/internal/agent/model"
	"github.com/keonho-kim/meca/internal/agent/tool"
	"github.com/keonho-kim/meca/internal/agent/work"
	"github.com/keonho-kim/meca/internal/commands/input"
	"github.com/keonho-kim/meca/internal/config/credentials"
	"github.com/keonho-kim/meca/internal/policy"
	"github.com/keonho-kim/meca/internal/storage/sqlite/sqlitetest"
)

func TestResumeSavedChain(t *testing.T) {
	ctx := t.Context()
	store := sqlitetest.NewStore(t, t.TempDir(), t.TempDir())
	tasks := []work.Task{{Objective: "build data", Members: 2}, {Objective: "import data", Predecessor: 1, AfterReport: true}, {Objective: "unrelated"}}
	if err := store.Plan(ctx, tasks, "public format"); err != nil {
		t.Fatal(err)
	}
	if ok, err := store.CancelTask(ctx, tasks[2].ID); err != nil || !ok {
		t.Fatal(err)
	}
	saved, err := store.SuspendedTasks(ctx)
	if err != nil || len(saved) != 2 {
		t.Fatal("unexpected recovery set", err)
	}
	started := make(chan work.Task, 2)
	service := &Service{Spawn: func(ctx context.Context, task work.Task) (Worker, error) {
		started <- task
		<-ctx.Done()
		return Worker{}, ctx.Err()
	}}
	c := &coordinator{reader: store, service: service, saved: saved, maxID: tasks[2].ID}
	c.base.Config.SwarmConcurrency = 1
	c.base.Vault = &credentials.Vault{}
	if err := c.base.Vault.Remember("fixture-credential"); err != nil {
		t.Fatal(err)
	}
	c.pressure = func() (bool, error) { return false, nil }
	defer c.Close()
	var list strings.Builder
	c.savedTasks(&list)
	if text := list.String(); !strings.Contains(text, "build data") || !strings.Contains(text, "import data") || strings.Contains(text, "unrelated") {
		t.Fatal("incorrect saved task list")
	}
	prepare := func(id int) (tool.Execution, error) {
		body, _ := json.Marshal(map[string]any{"task": id, "message": "use CSV fixture-credential"})
		return c.Prepare(ctx, policy.System, tool.Call{Name: "resume_task", Arguments: body})
	}
	if _, err := prepare(tasks[2].ID); err == nil {
		t.Fatal("abandoned work reopened")
	}
	op, err := prepare(tasks[1].ID)
	if err != nil {
		t.Fatal(err)
	}
	result, err := op.Execute(ctx)
	if err != nil || result.Effect == nil || result.Effect.Kind != "resumed" {
		t.Fatal("resume failed", err)
	}
	select {
	case task := <-started:
		if task.ID != tasks[0].ID || task.Members != 2 || task.Objective != "build data" {
			t.Fatal("recovery reordered or amended the prerequisite")
		}
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	target, err := store.LoadTask(ctx, tasks[1].ID)
	if err != nil || !strings.Contains(target.Objective, "use CSV [redacted]") || strings.Contains(target.Objective, "fixture-credential") {
		t.Fatal("target direction was lost or unmasked", err)
	}
	if _, err := op.Execute(ctx); err == nil {
		t.Fatal("replayed a committed resume")
	}
}

func TestDelegatedAttachmentSurvivesSourceReplacement(t *testing.T) {
	ctx := t.Context()
	root := t.TempDir()
	var imageBytes bytes.Buffer
	if err := png.Encode(&imageBytes, image.NewGray(image.Rect(0, 0, 5, 4))); err != nil {
		t.Fatal(err)
	}
	source := filepath.Join(root, "sample.png")
	if err := os.WriteFile(source, imageBytes.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{".", "../outside.png", source} {
		if _, err := input.FromFiles(ctx, root, "", []string{path}); err == nil {
			t.Fatalf("invalid attachment %s accepted", path)
		}
	}
	request, err := input.FromFiles(ctx, root, "review", []string{"sample.png"})
	if err != nil || len(request.Images) != 1 {
		t.Fatal("missing attachment", err)
	}
	if err := os.WriteFile(source, []byte("changed"), 0600); err != nil {
		t.Fatal(err)
	}
	store := sqlitetest.NewStore(t, t.TempDir(), root)
	if err := store.AppendMessage(ctx, store.Session().ID, model.Message{Role: "user", Content: request.Text, Images: request.Images}); err != nil {
		t.Fatal(err)
	}
	c := coordinator{reader: store}
	c.base.Images = request.Images
	for _, live := range []bool{true, false} {
		if !live {
			c.base.Images = nil
		}
		task := assignment{Share: []string{"image:" + request.Images[0].Digest, "b1"}}
		images, err := c.attachments(ctx, &task)
		if err != nil || len(images) != 1 || !bytes.Equal(images[0].Data, request.Images[0].Data) || len(task.Share) != 1 || task.Share[0] != "b1" {
			t.Fatal("shared attachment changed", err)
		}
	}
	other := coordinator{reader: sqlitetest.NewStore(t, t.TempDir(), root)}
	if _, err := other.attachments(ctx, &assignment{Share: []string{"image:" + request.Images[0].Digest}}); err == nil {
		t.Fatal("foreign session recovered private attachment")
	}
}
