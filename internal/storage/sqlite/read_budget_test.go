// Purpose: Enforce restoration bounds before payload hydration and preserve complete stored originals.
// Pattern: SQLite failure-path and preview contract tests.
// Usage: go test ./internal/storage/sqlite.
// Related: internal/storage/sqlite/read_budget.go, internal/storage/sqlite/timeline.go.
package sqlite

import (
	"strings"
	"testing"

	"github.com/keonho-kim/meca/internal/agent/model"
	"github.com/keonho-kim/meca/internal/storage/history"
)

func TestReadBudgetRejectsOriginalWithoutChangingIt(t *testing.T) {
	s := testStore(t)
	id := s.Session().ID
	text := strings.Repeat("x", 2<<20)
	if err := s.AppendMessage(t.Context(), id, model.Message{Role: "assistant", Content: text}); err != nil {
		t.Fatal(err)
	}

	page, _, err := s.TimelineSummaries(t.Context(), id, 0, 1, history.ReadBounds{MaxBytes: 4 << 20, TextBytes: 16 << 10})
	if err != nil || len(page) != 1 || len(page[0].Message.Content) != 16<<10 || !page[0].Truncated {
		t.Fatal("preview not bounded", err)
	}
	full, _, err := s.TimelineSummaries(t.Context(), id, 0, 1, history.ReadBounds{MaxBytes: 4 << 20})
	if err != nil || len(full) != 1 || full[0].Message.Content != text {
		t.Fatal("preview changed stored original", err)
	}
}

func TestReadBudgetExcludesPrivateContinuation(t *testing.T) {
	s := testStore(t)
	id := s.Session().ID
	if err := s.AppendMessage(t.Context(), id, model.Message{Role: "assistant", Content: "public", Reasoning: strings.Repeat("private", 100000)}); err != nil {
		t.Fatal(err)
	}
	page, _, err := s.TimelineSummaries(t.Context(), id, 0, 1, history.ReadBounds{MaxBytes: 64 << 10, TextBytes: 16 << 10})
	if err != nil || len(page) != 1 || page[0].Message.Content != "public" || page[0].Message.Reasoning != "" {
		t.Fatal("private payload entered preview", err)
	}
}

func TestDisplayMetadataPageFitsReadBudget(t *testing.T) {
	s := testStore(t)
	for range 4 {
		if err := s.AppendMessage(t.Context(), s.Session().ID, model.Message{Role: "assistant", Content: strings.Repeat("x", 1024)}); err != nil {
			t.Fatal(err)
		}
	}
	page, err := s.displayPage(t.Context(), s.Session().ID, 1<<62, 100, 1600)
	if err != nil || len(page) == 0 {
		t.Fatal(err)
	}
	bytes := 0
	for _, entry := range page {
		bytes += len(entry.record.body) + len(entry.record.refs) + len(entry.arguments)
	}
	if bytes > 1600 {
		t.Fatal("metadata page exceeded restoration budget before hydration", bytes)
	}
}
