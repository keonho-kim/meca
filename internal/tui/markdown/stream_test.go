// Purpose: Verify streaming Markdown matches complete rendering.
// Pattern: Feature-level behavior tests.
// Usage: go test ./internal/tui/markdown.
// Related: internal/tui/markdown/stream.go, internal/tui/markdown/render.go, internal/tui/markdown/stream_fence.go.
package markdown

import (
	"reflect"
	"slices"
	"strings"
	"testing"
)

func TestStreamMatchesCompleteRendering(t *testing.T) {
	for _, source := range []string{
		"# Title\n\nFirst **paragraph**.\n\nSecond paragraph.\n\nThird.\n\n끝 😀\n",
		"- one\n\n- two\n  continued\n\n  paragraph\n\nend\n",
		"before\n\n```go\nx := 1\n\n```\n\nafter\n\nlast",
		"title\n=====\n\n| a | b |\n|---|---|\n| 1 | 2 |\n\nnext",
		"before\n\n| Name | Description | State |\n|---|---|---:|\n| 파일 | **한글 👨‍👩‍👧‍👦 " + strings.Repeat("long text ", 12) + "** | OK |\n\nnext\n\nlast",
		"[later][id]\n\nother\n\n[id]: https://example.com\n",
		"[id]: /early\n\none\n\ntwo\n\nthree\n\n[resolved][id]\n\nfour\n\nfive\n\n[s][late]\n\nsix\n\nseven\n\n[late]: /end\n",
		"> quote\n>\n> more\n\n---\n\nlast\n\n",
	} {
		var stream Stream
		for at := range source {
			text := source[:at]
			if got, want := stream.Render(text, 80), Render(text, 80); !equalLines(got, want) {
				t.Fatalf("prefix %q:\ngot %#v\nwant %#v", text, got, want)
			}
		}
		if got := stream.Render(source, 80); !equalLines(got, Render(source, 80)) {
			t.Fatalf("complete %q: %#v", source, got)
		}
		for _, replacement := range []string{source + "new", "reset", ""} {
			if got := stream.Render(replacement, 80); !equalLines(got, Render(replacement, 80)) {
				t.Fatalf("replacement %q: %#v", replacement, got)
			}
		}
	}
}

func TestStreamTableResizesCommittedRows(t *testing.T) {
	source := "before\n\n| Name | Description |\n|---|---|\n| 파일 | " + strings.Repeat("설명 😀 ", 24) + " |\n\nafter\n\nlast"
	var stream Stream
	for _, width := range []int{80, 32, 120, 8, 80, 80, 0, 80} {
		if got, want := stream.Render(source, width), Render(source, width); !equalLines(got, want) {
			t.Fatalf("stale table layout at width %d:\ngot %#v\nwant %#v", width, got, want)
		}
	}
}

func FuzzStream(f *testing.F) {
	for _, text := range []string{"#", "0)", "a\n\nb\n\nc\n\n", "- a\n\n- b\n\nend", "```\ncode\n```\n\nend", "[a][b]\n\n[b]: https://example.com", strings.Repeat("- **item**\n", 8) + "\n--", strings.Repeat("1. item\n", 8) + "\n- other", strings.Repeat("- item\n  - nested\n", 6)} {
		f.Add(text)
	}
	f.Fuzz(func(t *testing.T, text string) {
		if len(text) > 8192 {
			t.Skip()
		}
		var stream Stream
		for at := 0; at <= len(text); at += max(1, len(text)/32) {
			got, want := stream.Render(text[:at], 80), Render(text[:at], 80)
			if !equalLines(got, want) {
				t.Fatalf("prefix %q: %#v want %#v", text[:at], got, want)
			}
		}
	})
}

func equalLines(a, b []Line) bool {
	return slices.EqualFunc(a, b, func(a, b Line) bool { return reflect.DeepEqual(a, b) })
}

func TestStreamBlockBoundaries(t *testing.T) {
	for _, text := range []string{
		"```go\r\nx := 1\r\n\r\n```\r\n\r\nafter",
		"```go\nx := 1\n\nvalue\n```\n\nafter",
		"before\n\nparagraph\n\n~~~lang\na\n\n\n끝 😀\n~~~\n\n# heading",
		"```\n\n\n",
		"````lang\n```\nnot closed\n  ````\n\nafter",
		"```\nref ]: literal\n~~~\n```\n\n[a][b]\n\n[b]: https://example.com",
		strings.Repeat("- **item** and `code`\n", 10) + "\n- loose\n\n  continuation\n\nend\n",
		strings.Repeat("1. numbered\n", 10) + "2. last\n\n# heading\n\nend",
		"# first\n\nparagraph\n\n" + strings.Repeat("- item\n  - nested\n  - child\n", 8) + "\n- next\n",
		strings.Repeat("- item\n\n", 8) + "- item\n- tight looking\n- last\n",
		strings.Repeat("- [x] done\n- [ ] todo\n", 5) + "\n---\n\nother",
		strings.Repeat("- item\n", 5) + "\n    code\n\n\tcode\n- last\n",
	} {
		var stream Stream
		for i := 0; i <= len(text); i++ {
			if got, want := stream.Render(text[:i], 80), Render(text[:i], 80); !equalLines(got, want) {
				t.Fatalf("prefix %q:\ngot %#v\nwant %#v", text[:i], got, want)
			}
		}
		if stream.RetainedBytes() == 0 {
			t.Fatal("retained resources were not accounted")
		}
	}
}
