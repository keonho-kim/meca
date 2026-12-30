// Purpose: Verify model-form cancellation, stale query rejection and secret-safe editing.
// Pattern: Virtual terminal and cancellable local HTTP tests.
// Usage: go test ./internal/tui/session -run TestModelForm.
// Related: internal/tui/session/model_form_setup.go, internal/tui/session/render_model.go, internal/tui/session/paste.go.
package session

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gdamore/tcell/v3"

	"github.com/keonho-kim/meca/internal/provider/connection"
	"github.com/keonho-kim/meca/internal/provider/httpclient"
	modelsettings "github.com/keonho-kim/meca/internal/tui/settings/model"
)

func openProvider(t *testing.T, a *app, kind connection.ProviderKind) *modelsettings.Form {
	t.Helper()
	a.openModel()
	f := a.connection.modelForm
	for i, p := range connection.Providers() {
		if p.Kind == kind {
			f.Provider = i
			f.Endpoint.Set(p.Endpoint)
			return f
		}
	}
	t.Fatalf("provider %s unavailable", kind)
	return nil
}

func openCatalog(t *testing.T, endpoint string) (*app, *modelsettings.Form) {
	t.Helper()
	a := fixture(t)
	ctx, cancel := context.WithTimeout(a.ctx, 5*time.Second)
	t.Cleanup(cancel)
	a.ctx = ctx
	f := openProvider(t, a, connection.OpenRouter)
	f.Endpoint.Set(endpoint)
	f.Row = modelsettings.Name
	a.press(tcell.KeyRight)
	return a, f
}

func TestModelFormMasksKeyAndPastesWithoutSaving(t *testing.T) {
	a := screenFixture(t)
	a.openModel()
	f := a.connection.modelForm
	f.Row = modelsettings.Credential
	a.press(tcell.KeyRight)
	a.pasteBoundary(true)
	a.runes("!quit-private-key")
	a.press(tcell.KeyEnter)
	a.pasteBoundary(false)
	body := modelScreen(a)
	if a.exit || f.Confirm || a.work.state.active() || !strings.Contains(body, "****") || strings.Contains(body, "!quit-private-key") || a.inputRegion.editor != nil {
		t.Fatal("credential exposed or paste submitted")
	}
	a.press(tcell.KeyEnter, tcell.KeyEscape)
	if a.page != "model" || f.Credential.String() != "!quit-private-key" {
		t.Fatal("confirmation Esc discarded the draft")
	}
	a.press(tcell.KeyEnter)
	a.runes("N")
	if a.page != "chat" || a.connection.modelForm != nil || f.Credential.String() != "" {
		t.Fatal("discard retained secret input")
	}
}

func TestModelFormCancelLookupKeepsDraft(t *testing.T) {
	started := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { close(started); <-r.Context().Done() }))
	defer server.Close()
	a := screenFixture(t)
	ctx, cancel := context.WithTimeout(a.ctx, 5*time.Second)
	defer cancel()
	a.ctx = ctx
	a.openModel()
	f := a.connection.modelForm
	f.Endpoint.Set(server.URL)
	f.Row = modelsettings.Name
	f.Name.Set("custom/model")
	a.press(tcell.KeyRight)
	select {
	case <-started:
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	a.press(tcell.KeyEscape)
	finishModelChange(t, a)
	if a.page != "model" || a.connection.modelForm != f || f.Endpoint.String() != server.URL || f.Name.String() != "custom/model" || a.connection.client != nil {
		t.Fatal("cancelled lookup changed the active connection or draft")
	}
}

func TestModelFormRejectsResultFromEarlierDraft(t *testing.T) {
	a := screenFixture(t)
	a.openModel()
	f := a.connection.modelForm
	c, err := connection.New(connection.VLLM, "")
	if err != nil {
		t.Fatal(err)
	}
	client, err := httpclient.NewClient(c, "")
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	previous := f.Revision
	f.Invalidate(true)
	next := connection.Selection{Connection: c, Model: "stale"}
	a.finishModelFormSetup(notice{FormRevision: previous, Client: client, Selection: &next, ModelForm: true})
	if f.Client != nil || f.Prepared != nil || a.connection.selection.Model != "" || a.status == "" {
		t.Fatal("stale draft result was adopted")
	}
}

func TestModelFormAcceptsTypingAndSaveWhileCatalogLoads(t *testing.T) {
	for _, decision := range []string{"y", "N"} {
		t.Run(decision, func(t *testing.T) {
			started, release := make(chan struct{}), make(chan struct{})
			var calls atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if calls.Add(1) == 1 {
					close(started)
					select {
					case <-release:
					case <-r.Context().Done():
						return
					}
				}
				fmt.Fprint(w, `{"data":[{"id":"alias"}]}`)
			}))
			defer server.Close()
			a, f := openCatalog(t, server.URL)
			select {
			case <-started:
			case <-a.ctx.Done():
				t.Fatal(a.ctx.Err())
			}
			a.runes("alias")
			if f.Name.String() != "alias" {
				t.Fatal("catalog lookup dropped typed input")
			}
			a.press(tcell.KeyEnter)
			a.runes(decision)
			if a.page != "chat" {
				t.Fatal("save decision did not return to chat")
			}
			close(release)
			finishModelChange(t, a)
			if decision == "y" && (a.connection.selection.Model != "alias" || a.connection.client == nil || a.connection.modelForm != nil) {
				t.Fatalf("queued save failed: %+v %s", a.connection.selection, a.status)
			}
			if decision == "N" && (a.connection.selection.Model != "" || a.connection.client != nil || a.connection.modelForm != nil) {
				t.Fatal("discarded catalog lookup committed settings")
			}
		})
	}
}

func TestModelFormShowsEnvironmentSourceOnlyAtDefaultEndpoint(t *testing.T) {
	const key = "private-environment-key"
	t.Setenv("OPENROUTER_API_KEY", key)
	a := screenFixture(t)
	f := openProvider(t, a, connection.OpenRouter)
	if screen := modelScreen(a); !strings.Contains(screen, "OPENROUTER_API_KEY") || strings.Contains(screen, key) || f.Credential.String() != "" {
		t.Fatal("expected only the variable name in the form")
	}
	f.Endpoint.Set("https://example.invalid/v1")
	if strings.Contains(modelScreen(a), "OPENROUTER_API_KEY") {
		t.Fatal("custom endpoint advertised an environment credential")
	}
}
