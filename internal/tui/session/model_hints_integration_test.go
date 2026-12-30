// Purpose: Verify catalog discovery and model saving share one screen and never generate a diagnostic implicitly.
// Pattern: Local HTTP and terminal integration tests.
// Usage: go test ./internal/tui/session -run TestModelHints.
// Related: internal/tui/session/model_form_setup.go, internal/provider/setup/setup.go.
package session

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/gdamore/tcell/v3"

	"github.com/keonho-kim/meca/internal/provider/connection"
	modelsettings "github.com/keonho-kim/meca/internal/tui/settings/model"
)

func TestModelHintsConnection(t *testing.T) {
	for _, mode := range []string{"candidate", "custom", "empty", "unavailable"} {
		t.Run(mode, func(t *testing.T) {
			var posts atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodGet {
					posts.Add(1)
					t.Error("settings generated a model response")
				}
				w.Header().Set("Content-Type", "application/json")
				if mode == "unavailable" {
					http.Error(w, "catalog unavailable", http.StatusNotFound)
					return
				}
				if mode == "empty" {
					fmt.Fprint(w, `{"data":[]}`)
					return
				}
				fmt.Fprint(w, `{"data":[{"id":"alpha","name":"Hidden Visionless"},{"id":"new-model","architecture":{"input_modalities":["text","image"],"output_modalities":["text"]},"supported_parameters":["tools"],"pricing":{"prompt":"0.00000025","completion":"0.000002"}}]}`)
			}))
			defer server.Close()
			a, f := openCatalog(t, server.URL)
			finishModelChange(t, a)
			if a.page != "model" || !f.Editing || posts.Load() != 0 {
				t.Fatal("catalog changed screens or generated a response")
			}
			if mode == "candidate" {
				if len(f.Hints) != 1 || f.Hints[0] != "new-model" {
					t.Fatal("unexpected initial recommendations", f.Hints)
				}
				a.runes("visionLESS hidden")
				if len(f.Hints) != 1 || f.Hints[0] != "alpha" {
					t.Fatal("did not find a model outside recommendations", f.Hints)
				}
				a.press(tcell.KeyCtrlU)
				if len(f.Hints) != 1 || f.Hints[0] != "new-model" {
					t.Fatal("clearing search did not restore recommendations", f.Hints)
				}
			}
			expected := "new-model"
			if mode != "candidate" {
				expected = "custom/model"
			}
			query := expected
			if mode == "candidate" {
				query = "NEW"
			}
			a.runes(query)
			if mode == "candidate" {
				a.render()
				if !strings.Contains(modelScreen(a), "$0.25 / $2") {
					t.Fatal("missing catalog prices")
				}
				a.press(tcell.KeyEnter)
			}
			a.press(tcell.KeyEnter)
			if !f.Confirm || a.connection.selection.Model != "" {
				t.Fatal("confirmation was bypassed")
			}
			a.runes("y")
			drainTask(t, a)
			if a.connection.selection.Model != expected || a.connection.client == nil || a.page != "chat" || posts.Load() != 0 {
				t.Fatalf("selection=%+v status=%s", a.connection.selection, a.status)
			}
		})
	}
}

func TestModelHintsRefreshOnReentry(t *testing.T) {
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Error("catalog lookup generated a model response")
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprintf(w, `{"data":[{"id":"model-%d","architecture":{"input_modalities":["text","image"],"output_modalities":["text"]},"supported_parameters":["tools"]}]}`, calls.Add(1))
	}))
	defer server.Close()
	a, f := openCatalog(t, server.URL)
	drainTask(t, a)
	if calls.Load() != 1 || len(f.Hints) != 1 || f.Hints[0] != "model-1" {
		t.Fatalf("initial catalog: calls=%d hints=%v", calls.Load(), f.Hints)
	}
	a.runes("model")
	if calls.Load() != 1 || a.work.state.active() {
		t.Fatal("typing fetched the catalog again")
	}
	a.press(tcell.KeyEscape, tcell.KeyRight)
	drainTask(t, a)
	if calls.Load() != 2 || f.Name.String() != "model" || len(f.Hints) != 1 || f.Hints[0] != "model-2" {
		t.Fatalf("refreshed catalog: calls=%d input=%q hints=%v", calls.Load(), f.Name.String(), f.Hints)
	}
	a.press(tcell.KeyEnter)
	if f.Name.String() != "model-2" || f.Editing || a.connection.selection.Model != "" || a.connection.client != nil {
		t.Fatal("refreshed selection did not remain an unsaved draft")
	}
}

func TestModelHintsEnterSavesHighlightedOpenAIModel(t *testing.T) {
	const id = "gpt-6.1-terra"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			http.Error(w, "image capability unknown", http.StatusBadRequest)
			return
		}
		fmt.Fprint(w, `{"data":[{"id":"gpt-6.1-sol","created":2},{"id":"gpt-6.1-terra","created":1}]}`)
	}))
	defer server.Close()
	a := fixture(t)
	f := openProvider(t, a, connection.OpenAI)
	f.Endpoint.Set(server.URL)
	editModelValue(a, modelsettings.Credential, "fixture-key")
	f.Row = modelsettings.Name

	f.Editing = true
	f.Models = []string{"gpt-6.1-sol", id}
	typeInput(a, "gpt-6.1")
	a.press(tcell.KeyDown, tcell.KeyEnter)
	if f.Confirm || f.ModelID() != id {
		t.Fatal("selection should only fill the field")
	}
	a.press(tcell.KeyEnter)
	if !f.Confirm || f.ModelID() != id {
		t.Fatal("review kept the query", f.ModelID())
	}
	a.runes("y")
	finishModelChange(t, a)
	if a.footerModel() != id || a.opts.Config.Model == nil || a.opts.Config.Model.Name != id {
		t.Fatal("wrong active or saved model", a.footerModel(), a.status)
	}
	a.openModel()
	f = a.connection.modelForm
	f.Row = modelsettings.Effort
	a.press(tcell.KeyLeft)
	if f.Effort != "max" || f.Thinking == nil || !*f.Thinking {
		t.Fatal("choosing a Terra effort did not enable reasoning")
	}
	f.Row = modelsettings.Thinking
	a.press(tcell.KeyRight)
	if f.Thinking == nil || *f.Thinking || f.Effort != "" {
		t.Fatal("turning off Terra reasoning retained the previous effort")
	}
}
