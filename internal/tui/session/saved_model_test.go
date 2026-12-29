// Purpose: Verify successful model selection is reused by new sessions while existing session choices remain authoritative.
// Pattern: Model connection and persistence integration test.
// Usage: go test ./internal/tui/session -run TestSavedModel.
// Related: internal/tui/session/connection.go, internal/tui/session/session.go, internal/config/model.go.
package session

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/keonho-kim/meca/internal/config"
	"github.com/keonho-kim/meca/internal/provider/connection"
	"github.com/keonho-kim/meca/internal/provider/setup"
)

func TestSavedModelReusedWithSessionPrecedence(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Method == http.MethodGet {
			fmt.Fprint(w, `{"data":[{"id":"test-model"},{"id":"session-model"}]}`)
			return
		}
		var request struct{ Messages []json.RawMessage }
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Error(err)
			return
		}
		reply := "Hello!"
		if err := json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": map[string]string{"content": reply}, "finish_reason": "stop"}}}); err != nil {
			t.Error(err)
		}
	}))
	defer server.Close()
	a := fixture(t)
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	a.ctx = ctx
	t.Cleanup(a.shutdown)
	conn, err := connection.New(connection.OpenRouter, server.URL)
	if err != nil {
		t.Fatal(err)
	}
	a.startModelSetup(modelSetupRequest{
		connection: conn, model: "test-model",
		remember: true,
		defaults: setup.Defaults{ContextLength: a.opts.Config.ContextLength, Thinking: a.opts.Config.Thinking},
		previous: a.connection.selection,
	})
	drainTask(t, a)
	cfg, err := config.Load(a.opts.State)
	if err != nil || cfg.Model == nil || cfg.Model.Name != "test-model" {
		t.Fatalf("default was not saved: %+v %v", cfg.Model, err)
	}
	for _, ownModel := range []string{"", "session-model"} {
		t.Run(ownModel, func(t *testing.T) {
			b := fixture(t)
			// Bound each model operation independently; fixture bootstrap and
			// previous restore cases do not consume this operation's deadline.
			ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
			defer cancel()
			b.ctx, b.opts.Config = ctx, cfg
			t.Cleanup(b.shutdown)
			if ownModel != "" {
				if err := b.opts.Store.SaveSelection(ctx, b.opts.Session.ID, connection.Selection{Connection: conn, Model: ownModel}); err != nil {
					t.Fatal(err)
				}
			}
			b.opts.UpdateConfig = func(context.Context, func(*config.Config)) (config.Config, error) {
				t.Error("restoration overwrote global default")
				return config.Config{}, nil
			}
			if err := b.restore(); err != nil {
				t.Fatal(err)
			}
			drainTask(t, b)
			want := ownModel
			if want == "" {
				want = "test-model"
			}
			selected, err := b.opts.Store.Selection(ctx, b.opts.Session.ID)
			if err != nil || selected.Model != want || b.connection.client == nil || b.connection.selection.Model != want {
				t.Fatalf("restored %+v %v", selected, err)
			}
		})
	}
}
