// Purpose: Verify localized image results remain compact in expanded and collapsed views.
// Pattern: Presentation regression tests.
// Usage: go test ./internal/tui/transcript -run TestImage.
// Related: internal/tui/transcript/image.go, internal/tui/locale/messages/en/tools.json.
package transcript

import (
	"encoding/json"
	"strings"
	"testing"

	runrecord "github.com/keonho-kim/meca/internal/agent/record"
	toolapi "github.com/keonho-kim/meca/internal/agent/tool"
	"github.com/keonho-kim/meca/internal/tui/locale"
)

func TestImageMetadataPresentation(t *testing.T) {
	e := runrecord.Event{Kind: "tool_succeeded", Text: "Image loaded", Call: &toolapi.Call{ID: "read", Name: "view_image", Arguments: json.RawMessage(`{"path":"shot.gif"}`)}, Output: json.RawMessage(`{"Path":"shot.gif","Format":"gif","MIME":"image/png","Width":100,"Height":200,"Representative":true}`)}
	for _, language := range []locale.Language{locale.Korean, locale.English} {
		f := Formatter{Language: language, Redact: func(s string) string { return s }}
		block := f.ToolBlock(e, true)
		for _, text := range []string{block.Text, block.Summary} {
			if !strings.Contains(text, "100 × 200") || !strings.Contains(text, "shot.gif") || strings.Contains(text, `"Width"`) {
				t.Fatalf("raw or incomplete image presentation: %s", text)
			}
		}
		if language == locale.Korean && !strings.Contains(block.Text, "이미지 보기") {
			t.Fatal("untranslated image result")
		}
	}
}
