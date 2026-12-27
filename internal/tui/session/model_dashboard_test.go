// Purpose: Verify the single-screen model settings and explicit save confirmation keyboard contract.
// Pattern: Virtual terminal behavior tests.
// Usage: go test ./internal/tui/session -run TestModelDashboard.
// Related: internal/tui/session/model_form.go, internal/tui/session/model_form_keys.go.
package session

import (
	"strings"
	"testing"

	"github.com/gdamore/tcell/v3"

	"github.com/keonho-kim/meca/internal/provider/connection"
	"github.com/keonho-kim/meca/internal/tui/locale"
	modelsettings "github.com/keonho-kim/meca/internal/tui/settings/model"
)

func modelScreen(a *app) string {
	a.render()
	w, h := a.screen.Size()
	var body strings.Builder
	for y := 0; y < h; y++ {
		body.WriteString(screenLine(a.screen, y, w))
		body.WriteByte('\n')
	}
	return body.String()
}

func TestModelDashboardShowsAllSettings(t *testing.T) {
	a := screenFixture(t)
	a.language = locale.English
	a.openModel()
	body := modelScreen(a)
	for _, label := range []string{"Provider", "Base URL", "API Key", "Model ID", "Thinking", "Thinking effort", "Save destination", "Connection diagnostics"} {
		if !strings.Contains(body, label) {
			t.Errorf("missing setting %q: %s", label, body)
		}
	}
}

func TestModelDashboardProviderChoices(t *testing.T) {
	a := screenFixture(t)
	a.openModel()
	f := a.connection.modelForm
	providers := connection.Providers()
	start := f.Provider
	for i := range providers {
		selected := providers[f.Provider]
		if selected.Kind == connection.OpenRouter || i == 0 {
			for _, size := range [][2]int{{80, 24}, {96, 24}, {32, 10}} {
				a.screen.SetSize(size[0], size[1])
				body := modelScreen(a)
				for _, p := range providers {
					if !strings.Contains(body, p.Label) {
						t.Errorf("%dx%d with %s selected hides %s", size[0], size[1], selected.Label, p.Label)
					}
				}
			}
		}
		a.screen.SetSize(32, 10)
		a.keyEvent(tcell.NewEventKey(tcell.KeyRight, "", 0))
		if f.Provider != (start+i+1)%len(providers) || !strings.Contains(modelScreen(a), providers[f.Provider].Label) {
			t.Fatalf("Right did not reveal the choice after %s", selected.Label)
		}
	}
	a.keyEvent(tcell.NewEventKey(tcell.KeyLeft, "", 0))
	if f.Provider != (start+len(providers)-1)%len(providers) || !strings.Contains(modelScreen(a), providers[f.Provider].Label) {
		t.Fatal("Left did not reveal the previous choice")
	}
}

func TestModelDashboardCatalogLivesInModelField(t *testing.T) {
	for _, language := range []locale.Language{locale.Korean, locale.English} {
		a := screenFixture(t)
		a.language = language
		a.openModel()
		body := modelScreen(a)
		if strings.Contains(body, "List models") || strings.Contains(body, "모델 조회") {
			t.Fatalf("standalone model catalog remains: %s", body)
		}
		a.connection.modelForm.Row = modelsettings.Destination
		a.keyEvent(tcell.NewEventKey(tcell.KeyDown, "", 0))
		if a.connection.modelForm.Row != modelsettings.Information {
			t.Fatal("model information does not follow the save destination")
		}
		a.keyEvent(tcell.NewEventKey(tcell.KeyDown, "", 0))
		if a.connection.modelForm.Row != modelsettings.Diagnostic {
			t.Fatal("connection diagnostics are not reachable")
		}
	}
}

func TestModelDashboardEnterAsksBeforeSaving(t *testing.T) {
	a := screenFixture(t)
	a.language = locale.English
	a.openModel()
	a.keyEvent(tcell.NewEventKey(tcell.KeyEnter, "", 0))
	if body := modelScreen(a); !strings.Contains(body, "Save current settings?") || !strings.Contains(body, "Y") || !strings.Contains(body, "N") || !strings.Contains(body, "Esc") {
		t.Fatalf("save confirmation missing: %s", body)
	}
	a.keyEvent(tcell.NewEventKey(tcell.KeyEscape, "", 0))
	if a.page != "model" || strings.Contains(modelScreen(a), "Save current settings?") {
		t.Fatal("Esc did not return to settings")
	}
	a.keyEvent(tcell.NewEventKey(tcell.KeyEnter, "", 0))
	a.keyEvent(tcell.NewEventKey(tcell.KeyRune, "N", 0))
	if a.page != "chat" || a.connection.selection.Model != "" {
		t.Fatal("n did not discard and return to chat")
	}
}

func TestModelDashboardKeymapMatchesFocusedRow(t *testing.T) {
	a := screenFixture(t)
	a.openModel()
	f := a.connection.modelForm
	f.Row = modelsettings.Endpoint
	if labels := keymapLabels(t, a); labels["→"] != "입력" || labels["←"] != "" {
		t.Fatal(labels)
	}
	a.keyEvent(tcell.NewEventKey(tcell.KeyRight, "", 0))
	if !f.Editing {
		t.Fatal("right did not enter the text field")
	}
	a.keyEvent(tcell.NewEventKey(tcell.KeyDown, "", 0))
	if f.Row != modelsettings.Credential || f.Editing {
		t.Fatal("down did not move to the next setting")
	}
	f.Row = modelsettings.Thinking
	if labels := keymapLabels(t, a); labels["→"] != "" {
		t.Fatal("unknown capabilities advertised an executable toggle")
	}
	a.keyEvent(tcell.NewEventKey(tcell.KeyEnter, "", 0))
	if labels := keymapLabels(t, a); labels["Y"] == "" || labels["Shift+N"] == "" || labels["Esc"] != "설정 계속" {
		t.Fatal(labels)
	}
}
