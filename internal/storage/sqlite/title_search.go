// Purpose: Search a picker-owned title snapshot with substring semantics for any language.
// Pattern: Lazy, normalized labels owned by the open picker.
// Usage: The picker owns the labels until selection and invalidates edited rows.
// Related: internal/tui/startup/resume.go, internal/storage/sqlite/conversations.go.
package sqlite

import (
	"context"
	"errors"
	"strings"
	"unicode"
	"unicode/utf8"

	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	"github.com/keonho-kim/meca/internal/diagnostics/fault"
	session "github.com/keonho-kim/meca/internal/storage/session"
)

type TitleSearch struct {
	Items  []session.Conversation
	labels []string
}

// Replace invalidates only the edited label in the shared picker snapshot.
func (t *TitleSearch) Replace(row session.Conversation) {
	for i, old := range t.Items {
		if old.Session == row.Session {
			t.Items[i] = row
			if i < len(t.labels) {
				t.labels[i] = ""
			}
			return
		}
	}
}

func (t *TitleSearch) Find(ctx context.Context, query string) ([]session.Conversation, error) {
	query = strings.ToLower(strings.TrimSpace(query))
	if query == "" {
		return t.Items, ctx.Err()
	}
	if len(t.labels) != len(t.Items) {
		t.labels = make([]string, len(t.Items))
	}
	var hits []session.Conversation
	for i, c := range t.Items {
		if i%128 == 0 && ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if t.labels[i] == "" {
			t.labels[i] = strings.ToLower(c.Summary + "\n" + c.LastRequest + "\n" + c.DisplayRoot + "\n" + c.ID)
		}
		if strings.Contains(t.labels[i], query) {
			hits = append(hits, c)
		}
	}
	return hits, ctx.Err()
}

// SaveTitle takes the same writer lease as execution, so a busy session cannot be edited.
func (s *Sessions) SaveTitle(ctx context.Context, value session.Conversation) (err error) {
	if strings.TrimSpace(value.Summary) == "" || strings.IndexFunc(value.Summary, unicode.IsControl) >= 0 || utf8.RuneCountInString(value.Summary) > 80 {
		return fault.Errorf(diag.SqliteInvalidSessionSummary)
	}
	store, err := s.Open(ctx, value.ProjectRoot, value.ID)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, store.Close()) }()
	lease, err := store.LeaseSession()
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, lease.Close()) }()
	_, err = store.execWrite(ctx, "UPDATE session_options SET pinned=?,title=? WHERE singleton=1", value.Pinned, value.Summary)
	return err
}
