// Purpose: Keep the strongest field and first visible matching line independent.
// Pattern: Ranking and excerpt contract tests.
// Usage: go test ./internal/skills/search.
// Related: internal/skills/search/query.go, internal/skills/search/markdown.go.
package search

import (
	"slices"
	"testing"
)

func TestLaterHeadingsCanPromoteBodyMatches(t *testing.T) {
	q := New("C++ 표")
	const id = "project:guide"
	q.Add(id, "a.md", "", "# Notes\nC++ 표 in body")
	q.Add(id, "b.md", "", "# Notes\nC++ example\n표 example\n## C++ 표")
	q.Add(id, "c.md", "", "# C++ 표\nFirst line\n<!-- C++ -->\n~~~\n표 code\n~~~\nVisible 표\nLater C++")
	q.Add(id, "d.md", "", "# C++\n~~~\n표\n~~~")
	q.Add(id, "e.md", "C++ 표", "Visible C++\n# Later title")

	want := []Match{
		{ID: id, Path: "c.md", Title: "C++ 표", Excerpt: "Visible 표"},
		{ID: id, Path: "e.md", Title: "Later title", Excerpt: "Visible C++"},
		{ID: id, Path: "b.md", Title: "Notes", Excerpt: "C++ example"},
		{ID: id, Path: "a.md", Title: "Notes", Excerpt: "C++ 표 in body"},
	}
	if got := q.Results(); !slices.Equal(got, want) {
		t.Fatalf("unexpected ranking or previews: %+v", got)
	}
}
