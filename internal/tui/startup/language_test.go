// Purpose: Verify the saved language controls the conversation picker independently of the host locale.
// Pattern: Virtual terminal startup tests.
// Usage: go test ./internal/tui/startup -run TestLanguage.
// Related: internal/tui/startup/resume.go, internal/tui/locale/preference.go.
package startup

import (
	"strings"
	"testing"

	"github.com/keonho-kim/meca/internal/config"
)

func TestLanguageConversationPicker(t *testing.T) {
	for _, test := range []struct {
		preference config.Language
		host, want string
	}{{config.LanguageKorean, "C", "대화 선택"}, {config.LanguageEnglish, "ko_KR.UTF-8", "Choose conversation"}} {
		t.Run(string(test.preference), func(t *testing.T) {
			t.Setenv("LC_ALL", test.host)
			screen := emptyPicker(t, 80, 12, test.preference)
			var header strings.Builder
			for x := 0; x < 80; {
				text, _, width := screen.Get(x, 0)
				header.WriteString(text)
				x += max(1, width)
			}
			if !strings.Contains(header.String(), test.want) {
				t.Fatalf("configured language not used: %q", header.String())
			}
		})
	}
}
