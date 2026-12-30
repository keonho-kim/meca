// Purpose: Resolve a configured UI language before consulting the host locale.
// Pattern: Presentation policy.
// Usage: Conversation selection, session startup and language changes call Resolve.
// Related: internal/config/language.go, internal/locale/system.go, internal/tui/session/language.go.
package locale

import (
	"context"
	"os"
	"path/filepath"

	"github.com/keonho-kim/meca/internal/config"
)

func Resolve(ctx context.Context, preference config.Language) Language {
	if preference == config.LanguageAuto {
		return detect(os.Getenv, func() string { return nativeLanguage(ctx) })
	}
	for index, definition := range languages {
		if definition.preference == preference {
			return Language(index)
		}
	}
	return English
}

// FromState is for commands that run before startup or during recovery.
// A missing or unreadable profile must not prevent help, installation or removal.
func FromState(ctx context.Context, state string) Language {
	if state != "" {
		if info, err := os.Lstat(filepath.Join(state, config.Filename)); err == nil && info.Mode().IsRegular() {
			if cfg, err := config.Load(state); err == nil {
				return Resolve(ctx, cfg.Language)
			}
		}
	}
	return Resolve(ctx, config.LanguageAuto)
}
