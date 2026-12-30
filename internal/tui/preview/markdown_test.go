// Purpose: Verify preview bounds, raw switching and content-cache invalidation.
// Pattern: Presentation contract tests.
// Usage: go test ./internal/tui/preview -run TestMarkdownLayout.
// Related: internal/tui/preview/markdown.go, internal/tui/preview/raw.go.
package preview

import (
	"strings"
	"testing"

	"github.com/keonho-kim/meca/internal/locale"
	"github.com/rivo/uniseg"
)

func TestMarkdownLayoutModesAndRefresh(t *testing.T) {
	p := Layout{Path: "guide.markdown", Content: "# Heading\n\n**bold** text\n\n| Name | Detail |\n| --- | --- |\n| item | a longer cell body |\n\n```mermaid\ngraph TD\nA --> B\n```\n"}
	for _, width := range []int{80, 26} {
		rows := p.Window(width, 0, p.Count(width), locale.English)
		var text strings.Builder
		for _, row := range rows {
			if uniseg.StringWidth(row.Text) > width {
				t.Fatalf("preview exceeded %d columns: %q", width, row.Text)
			}
			text.WriteString(row.Text + "\n")
		}
		visible := text.String()
		if !p.Rendered() || !strings.Contains(visible, "Heading") || !strings.Contains(visible, "bold text") ||
			strings.Contains(visible, "# Heading") || strings.Contains(visible, "**bold**") || !strings.Contains(visible, "A --> B") {
			t.Fatalf("rendered Markdown or Mermaid source lost: %s", visible)
		}
	}
	p.Raw = true
	rows := p.Window(80, 0, 3, locale.English)
	if p.Rendered() || len(rows) == 0 || strings.TrimSpace(rows[0].Text) != "1 | # Heading" {
		t.Fatalf("raw preview lost numbering or changed the source: %+v", rows)
	}
	if p.formatted.Text != "" {
		t.Fatal("switching to raw retained the previous preview")
	}
	p.Raw, p.Content, p.Truncated = false, "# Updated\n", true
	rows = p.Window(80, 0, p.Count(80), locale.English)
	var text strings.Builder
	for _, row := range rows {
		text.WriteString(row.Text + "\n")
	}
	if strings.Contains(text.String(), "Heading") || !strings.Contains(text.String(), "Updated") || rows[len(rows)-1].Text != previewTruncated {
		t.Fatalf("changed content reused old rows or lost truncation: %s", text.String())
	}
	p.Content = ""
	p.Count(80)
	if p.formatted.Text != "" || p.content != "" || p.index != nil {
		t.Fatal("empty preview retained its previous layout or source")
	}
}
