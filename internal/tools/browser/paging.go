// Purpose: Consume one UTF-8 page at the current cursor and release its file on exhaustion.
// Pattern: Session-serialized forward-only artifact reader.
// Usage: Session.Run holds the session gate while page checks and advances the cursor.
// Related: internal/tools/browser/results.go, internal/tools/browser/session.go.
package browser

import (
	"context"

	toolapi "github.com/keonho-kim/meca/internal/agent/tool"
	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	"github.com/keonho-kim/meca/internal/diagnostics/fault"
)

// Cursors returns only live continuation metadata for the current mask revision.
func (s *Session) Cursors(ctx context.Context) ([]toolapi.ObservationCursor, error) {
	select {
	case s.gate <- struct{}{}:
		defer func() { <-s.gate }()
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	var cursors []toolapi.ObservationCursor
	mask := s.maskVersion()
	for i := len(s.results) - 1; i >= 0; i-- {
		r := s.results[i]
		if !s.stopped && r.body.Cursor() != "" && r.mask == mask {
			cursors = append(cursors, toolapi.ObservationCursor{Tool: toolapi.BrowserInspect, Cursor: r.body.Cursor()})
		}
	}
	if mask != s.maskVersion() {
		return nil, nil
	}
	if s.documents != nil {
		cursors = append(cursors, s.documents.Cursors()...)
	}
	return cursors, nil
}

func (r storedResult) receipt(body string) Page {
	return Page{URL: r.url, id: r.id, Text: body, Untrusted: true, NextCursor: r.body.Cursor()}
}

func (r storedResult) unchanged() Page {
	page := r.receipt("")
	page.Unchanged = true
	return page
}

func (s *Session) page(r Request) (Page, error) {
	for i := range s.results {
		result := &s.results[i]
		if r.Cursor == "" || result.body.Cursor() != r.Cursor {
			continue
		}
		if result.mask != s.maskVersion() {
			break
		}
		limit := r.Limit
		if limit == 0 {
			limit = 8192
		}
		text, ok, err := result.body.Consume(limit, func() bool { return result.mask == s.maskVersion() })
		if err != nil {
			return Page{}, err
		}
		if ok {
			return result.receipt(text), nil
		}
		break
	}
	return Page{}, fault.Errorf(diag.BrowserResult)
}
