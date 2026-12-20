// Purpose: Bound catalog lifetimes without permanently consuming reader capacity.
// Pattern: Deterministic cache lifetime behavior tests.
// Usage: go test -race ./internal/skills -run TestCatalogRetention.
// Related: internal/skills/catalog_retention.go, internal/skills/reader.go.
package skills

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/keonho-kim/meca/internal/skills/instruction"
)

func TestCatalogRetentionExpiresAndEvictsIndependentSnapshots(t *testing.T) {
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	r := New(t.TempDir(), t.TempDir(), Options{Now: func() time.Time { return now }})
	for i := range catalogSnapshots + 1 {
		s := &catalogSnapshot{id: fmt.Sprint(i), at: now, items: []catalogEntry{newCatalogEntry(instruction.Metadata{Name: fmt.Sprint(i)})}}
		if _, err := r.retainCatalog(s); err != nil {
			t.Fatal(err)
		}
		now = now.Add(time.Second)
	}
	if _, err := r.pageSnapshot(t.Context(), "0"); !errors.Is(err, ErrInvalid) {
		t.Fatal("old snapshot not evicted", err)
	}
	if _, err := r.pageSnapshot(t.Context(), "1"); err != nil {
		t.Fatal("live independent traversal lost", err)
	}
	now = now.Add(catalogLifetime + time.Second)
	if _, err := r.pageSnapshot(t.Context(), "1"); !errors.Is(err, ErrInvalid) {
		t.Fatal("expired cursor accepted", err)
	}
	if _, err := r.retainCatalog(&catalogSnapshot{id: "large", at: now, items: []catalogEntry{newCatalogEntry(instruction.Metadata{Description: strings.Repeat("x", catalogBytes)})}}); !errors.Is(err, ErrLimit) {
		t.Fatal("oversized snapshot retained", err)
	}
}
