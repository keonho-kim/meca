//go:build !tui

// Purpose: Verify server request ownership also drives the existing team runtime and attributed events.
// Pattern: Composition integration test using the existing scripted team model.
// Usage: go test -race ./cmd/meca -run TestServerTeamRequest.
// Related: cmd/meca/server_session.go, cmd/meca/team_test.go, internal/commands/server/tasks.go.
package main

import (
	"context"
	"fmt"
	"path/filepath"
	"testing"
	"time"

	conversationruntime "github.com/keonho-kim/meca/internal/commands/conversation"
	"github.com/keonho-kim/meca/internal/commands/server"
	"github.com/keonho-kim/meca/internal/config"
	"github.com/keonho-kim/meca/internal/config/credentials"
	"github.com/keonho-kim/meca/internal/provider/connection"
	"github.com/keonho-kim/meca/internal/provider/setup"
	"github.com/keonho-kim/meca/internal/runtime/receipt"
	"github.com/keonho-kim/meca/internal/storage/serverrequests"
)

func TestServerTeamRequest(t *testing.T) {
	home, project := t.TempDir(), t.TempDir()
	cfg, state, sessions := runtimeFixture(t, home, false)
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()

	ledger, err := serverrequests.Open(ctx, filepath.Join(state, "server-requests"), receipt.ProjectScope(project))
	if err != nil {
		t.Fatal(err)
	}
	defer ledger.Close()
	vault := &credentials.Vault{State: state}
	model := &teamModel{steps: map[string]int{}}
	conn, err := connection.New(connection.Ollama, "http://127.0.0.1:11434")
	if err != nil {
		t.Fatal(err)
	}
	projectStore := projectSessions{workspace: testWorkspace(t, home, state, project, vault), stores: sessions, project: project, display: project}
	app, err := server.New(ctx, server.Options{Config: cfg, Ledger: ledger,
		Open: func(ctx context.Context, id string, create bool, defaults config.Config) (*server.Conversation, error) {
			c, err := projectStore.open(ctx, id, create, defaults)
			if err != nil {
				return nil, err
			}
			c.Model = conversationruntime.NewModel(model, nil)
			c.InheritsModel = false
			c.Runtime.Selection = connection.Selection{Connection: conn, Model: "test-model"}
			return c, nil
		},
		List: sessions.ProjectSessionList(project),
		PrepareModel: func(context.Context, connection.Selection, string, setup.Defaults) (server.PreparedModel, error) {
			return server.PreparedModel{}, fmt.Errorf("unexpected model setup")
		},
		UpdateConfig: func(ctx context.Context, apply func(*config.Config)) (config.Config, error) {
			return config.Update(ctx, state, apply)
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := app.Close(); err != nil {
			t.Error(err)
		}
	}()
	selected, err := app.Select(ctx, "", true)
	if err != nil {
		t.Fatal(err)
	}
	enabled := true
	if _, err := app.Configure(ctx, app.State().Session.ID, server.ExecutionSettings{Team: &enabled}); err != nil {
		t.Fatal(err)
	}
	cursor := selected.Cursor
	task, err := app.Start(ctx, selected.Session.ID, "server-team-request", "Create independent contributions inside the project.")
	if err != nil {
		t.Fatal(err)
	}
	agents := map[string]bool{}
	finished := false
	for !finished {
		batch, err := app.Next(ctx, cursor)
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range batch.Events {
			cursor = e.Cursor
			if e.Record.Agent != "" {
				agents[e.Record.Agent] = true
			}
			finished = finished || e.Record.Kind == "request_finished"
		}
	}
	status, err := app.TaskStatus(ctx, task.ID)
	if err != nil || status.Status != "answered" || len(agents) < 2 {
		t.Fatal(status, agents, err)
	}
}
