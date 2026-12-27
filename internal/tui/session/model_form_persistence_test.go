// Purpose: Verify confirmed model settings persist credentials and controls while partial failures remain explicit.
// Pattern: Temporary-storage, controlled key-store and HTTP integration tests.
// Usage: go test ./internal/tui/session -run TestModelForm.
// Related: internal/tui/session/model_form_setup.go, internal/commands/modelchange/commit.go, internal/config/model.go.
package session

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/gdamore/tcell/v3"

	"github.com/keonho-kim/meca/internal/config"
	"github.com/keonho-kim/meca/internal/provider/connection"
	"github.com/keonho-kim/meca/internal/provider/httpclient"
	"github.com/keonho-kim/meca/internal/provider/setup"
	"github.com/keonho-kim/meca/internal/storage/credentialstore"
	modelsettings "github.com/keonho-kim/meca/internal/tui/settings/model"
)

func editModelValue(a *app, row int, value string) {
	a.connection.modelForm.Row = row
	a.keyEvent(tcell.NewEventKey(tcell.KeyRight, "", 0))
	a.keyEvent(tcell.NewEventKey(tcell.KeyCtrlU, "", 0))
	a.keyEvent(tcell.NewEventKey(tcell.KeyRune, value, 0))
	a.keyEvent(tcell.NewEventKey(tcell.KeyEscape, "", 0))
}

func TestModelFormConfirmedGlobalSettingsSurviveReconnect(t *testing.T) {

	a := fixture(t)
	secret := "private-form-test-key"
	var posts atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			posts.Add(1)
			t.Error("model settings generated a response")
		}
		if r.URL.Path != "/api/v1/models" || r.Header.Get("Authorization") != "Bearer "+secret {
			t.Error("wrong metadata route or credential")
		}
		fmt.Fprint(w, `{"data":[{"id":"alias","architecture":{"input_modalities":["text","image"],"output_modalities":["text"]},"supported_parameters":["tools"],"reasoning":{"supported_efforts":["low","high"],"default_effort":"low","default_enabled":false}}]}`)
	}))
	defer server.Close()
	a.openModel()
	f := a.connection.modelForm
	for i, p := range connection.Providers() {
		if p.Kind == connection.OpenRouter {
			f.Provider = i
		}
	}
	editModelValue(a, modelsettings.Endpoint, server.URL)
	editModelValue(a, modelsettings.Credential, secret)
	a.keyEvent(tcell.NewEventKey(tcell.KeyDown, "", 0))
	a.keyEvent(tcell.NewEventKey(tcell.KeyLeft, "", 0))
	a.keyEvent(tcell.NewEventKey(tcell.KeyDown, "", 0))
	if f.Row != modelsettings.Name {
		t.Fatal("OpenRouter routing must precede the model ID")
	}
	a.keyEvent(tcell.NewEventKey(tcell.KeyRight, "", 0))
	drainTask(t, a)
	a.keyEvent(tcell.NewEventKey(tcell.KeyRune, "ali", 0))
	a.keyEvent(tcell.NewEventKey(tcell.KeyEnter, "", 0))
	f.Row = modelsettings.Thinking
	a.keyEvent(tcell.NewEventKey(tcell.KeyRight, "", 0))
	drainTask(t, a)
	if f.Thinking == nil || *f.Thinking || f.Effort != "low" {
		t.Fatal("declared OFF and strength were not resolved")
	}
	if a.connection.client != nil || a.connection.selection.Model != "" || a.opts.Config.Model != nil {
		t.Fatal("metadata preparation committed the draft")
	}
	if _, err := os.Stat(filepath.Join(a.opts.State, credentialstore.Filename)); !os.IsNotExist(err) {
		t.Fatalf("key saved before confirmation: %v", err)
	}
	a.keyEvent(tcell.NewEventKey(tcell.KeyRight, "", 0))
	f.Row = modelsettings.Effort
	a.keyEvent(tcell.NewEventKey(tcell.KeyRight, "", 0))
	a.keyEvent(tcell.NewEventKey(tcell.KeyEnter, "", 0))
	a.keyEvent(tcell.NewEventKey(tcell.KeyRune, "y", 0))
	finishModelChange(t, a)
	if a.page != "chat" || a.connection.modelForm != nil || a.connection.selection.Effort() != "high" || a.connection.selection.Thinking == nil || !*a.connection.selection.Thinking {
		t.Fatalf("saved=%+v status=%s", a.connection.selection, a.status)
	}
	cfg, err := config.Load(a.opts.State)
	if err != nil || cfg.Model == nil {
		t.Fatalf("config=%+v err=%v", cfg, err)
	}
	saved, err := cfg.Model.Selection()
	if err != nil || saved.Effort() != "high" || saved.Thinking == nil || !*saved.Thinking {
		t.Fatalf("stored defaults=%+v err=%v", saved, err)
	}
	key, err := a.opts.Vault.Get(a.ctx, saved.Connection.CredentialRef, saved.Connection.CredentialScope())
	if err != nil || key != secret {
		t.Fatalf("credential=%q err=%v", key, err)
	}
	body, err := os.ReadFile(filepath.Join(a.opts.State, config.Filename))
	if err != nil || strings.Contains(string(body), secret) {
		t.Fatal("credential leaked into config")
	}
	prepared, err := setup.Prepare(a.ctx, saved.Connection, "", saved.Model, setup.Defaults{}, saved, a.opts.Vault)
	if err != nil {
		t.Fatal(err)
	}
	defer prepared.Client.Close()
	restored := modelsettings.New(saved)
	if saved.Model != "alias:floor" || restored.Name.String() != "alias" || restored.ModelID() != saved.Model || prepared.Selection.Details.ID != saved.Model {
		t.Fatal("routing or catalog binding lost on reconnect")
	}
	if prepared.Selection.Effort() != "high" || prepared.Selection.Thinking == nil || !*prepared.Selection.Thinking || posts.Load() != 0 {
		t.Fatal("saved controls lost on reconnect or diagnostic was generated")
	}
}

func TestModelFormGlobalFailureKeepsCommittedSession(t *testing.T) {
	a := fixture(t)
	c, err := connection.New(connection.VLLM, "")
	if err != nil {
		t.Fatal(err)
	}
	a.connection.client, err = httpclient.NewClient(c, "")
	if err != nil {
		t.Fatal(err)
	}
	off := false
	a.connection.selection = connection.Selection{Connection: c, Model: "alias", Thinking: &off, ThinkingSupported: true}
	a.opts.UpdateConfig = func(context.Context, func(*config.Config)) (config.Config, error) {
		return config.Config{}, errors.New("default write failed")
	}
	a.openModel()
	a.connection.modelForm.Row = modelsettings.Thinking
	a.keyEvent(tcell.NewEventKey(tcell.KeyRight, "", 0))
	a.keyEvent(tcell.NewEventKey(tcell.KeyEnter, "", 0))
	a.keyEvent(tcell.NewEventKey(tcell.KeyRune, "y", 0))
	finishModelChange(t, a)
	if a.page != "chat" || a.connection.modelForm != nil || !strings.Contains(a.status, "default write failed") || a.connection.selection.Thinking == nil || !*a.connection.selection.Thinking {
		t.Fatalf("selection=%+v status=%s", a.connection.selection, a.status)
	}
	saved, err := a.opts.Store.Selection(a.ctx, a.opts.Session.ID)
	if err != nil || saved.Thinking == nil || !*saved.Thinking || a.opts.Config.Model != nil {
		t.Fatalf("partial commit lost: %+v %v", saved, err)
	}
}
