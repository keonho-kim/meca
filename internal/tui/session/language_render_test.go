// Purpose: Verify native language choices remain visible and preview originals stay literal.
// Pattern: Simulated terminal presentation contracts.
// Usage: go test ./internal/tui/session -run 'TestLanguageChoicesVisible|TestLocalizedFilePreview'.
// Related: internal/tui/view/panels.go, internal/tui/preview/state.go.
package session

import (
	"strings"
	"testing"

	"github.com/gdamore/tcell/v3"

	"github.com/keonho-kim/meca/internal/config"
	"github.com/keonho-kim/meca/internal/locale"
	"github.com/keonho-kim/meca/internal/tui/preview"
)

func TestLanguageChoicesVisible(t *testing.T) {
	a := screenFixture(t)
	for _, width := range []int{40, 100} {
		a.screen.SetSize(width, 18)
		for _, choice := range languageChoices {
			if choice.Value == config.LanguageAuto {
				continue
			}
			a.opts.Config.Language = choice.Value
			a.language = locale.Resolve(a.ctx, choice.Value)
			a.showConfig()
			a.configKey(tcell.KeyTab)
			a.render()
			if languageChoices[a.configPanel.details.language].Value != choice.Value || !strings.Contains(strings.Join(screenRows(a, 18), " "), choice.Label) {
				t.Errorf("%s at %d columns: selected native label is hidden: %q", choice.Value, width, screenRows(a, 18))
			}
		}
	}
}

func TestLocalizedFilePreview(t *testing.T) {
	a := fixture(t)
	a.page, a.language = "files", locale.French
	p := &preview.State{Path: "source.txt", Content: "Interface language\n추론", Full: true, Truncated: true}
	key := p.Snapshot(80)
	layout, err := preview.Build(a.ctx, key)
	if err != nil || !p.Apply(key, layout) {
		t.Fatal("preview layout unavailable", err)
	}
	a.files.filePreview = p
	a.render()
	if !strings.Contains(screenLine(a.screen, 2, 80), "Interface language") || !strings.Contains(screenLine(a.screen, 3, 80), "추론") {
		t.Fatal("preview translated source content")
	}
	if !strings.Contains(screenLine(a.screen, 4, 80), "Aperçu limité aux 16 premiers MiB") {
		t.Fatalf("preview notice did not follow the active language: %q", screenLine(a.screen, 4, 80))
	}
	a.files.filePreview = &preview.State{Full: true, Error: "Interface language"}
	a.render()
	if !strings.Contains(screenLine(a.screen, 2, 80), "Interface language") {
		t.Fatal("preview translated a literal read failure")
	}
}
