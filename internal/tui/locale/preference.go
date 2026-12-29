// Purpose: Resolve a configured UI language before consulting the host locale.
// Pattern: Presentation policy.
// Usage: Conversation selection, session startup and language changes call Resolve.
// Related: internal/config/language.go, internal/tui/locale/system.go, internal/tui/session/language.go.
package locale

import (
	"context"
	"os"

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
