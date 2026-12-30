// Purpose: Verify explicit language preferences override the host locale and auto follows it.
// Pattern: Deterministic environment boundary tests.
// Usage: go test ./internal/locale -run TestLanguagePreference.
// Related: internal/locale/preference.go, internal/config/language.go.
package locale

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/keonho-kim/meca/internal/config"
)

func TestLanguagePreference(t *testing.T) {
	t.Setenv("LC_ALL", "C")
	if Resolve(context.Background(), config.LanguageKorean) != Korean || Resolve(context.Background(), config.LanguageAuto) != English {
		t.Fatal("explicit Korean did not override the host locale")
	}
	t.Setenv("LC_ALL", "ko_KR.UTF-8")
	t.Setenv("LANGUAGE", "")
	if Resolve(context.Background(), config.LanguageEnglish) != English || Resolve(context.Background(), config.LanguageAuto) != Korean {
		t.Fatal("explicit English or automatic locale selection failed")
	}
}

// Help and maintenance commands also run before the first installation.
func TestCommandLanguage(t *testing.T) {
	t.Setenv("LC_ALL", "ja_JP.UTF-8")
	t.Setenv("LANGUAGE", "")
	state := filepath.Join(t.TempDir(), ".meca")
	if FromState(t.Context(), state) != Japanese {
		t.Fatal("host locale ignored before setup")
	}
	if _, err := os.Stat(state); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("reading the language created a profile", err)
	}
	if _, err := config.Update(t.Context(), state, func(c *config.Config) { c.Language = config.LanguagePortuguese }); err != nil {
		t.Fatal(err)
	}
	if FromState(t.Context(), state) != Portuguese {
		t.Fatal("CLI did not follow the saved language")
	}
}
