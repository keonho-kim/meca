// Purpose: Reuse one recent rendered body without promoting WebFetch credentials or network access.
// Pattern: Session-owned, revision-bound read view with lazy interactive navigation.
// Usage: Session.Run consults this view only before a live helper has started.
// Related: internal/tools/browser/webfetch.go, internal/tools/browser/session.go.
package browser

import (
	"context"
	"strings"
	"time"

	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	"github.com/keonho-kim/meca/internal/diagnostics/fault"
)

type documentView struct {
	address, text string
	mask          int
	until         time.Time
}

// Chrome inserts a slash after a bare authority. Keep all other URL bytes,
// including subpath trailing slashes, query and fragment, significant.
func pageLocation(address string) string {
	_, rest, ok := strings.Cut(address, "://")
	if !ok {
		return address
	}
	i := strings.IndexAny(rest, "/?#")
	if i == -1 {
		return address + "/"
	}
	if rest[i] == '/' {
		return address
	}
	return address[:len(address)-len(rest)+i] + "/" + rest[i:]
}

func (s *Session) reuseDocument(ctx context.Context, r Request) (Page, bool, error) {
	if s.recent.mask != s.maskVersion() || !time.Now().Before(s.recent.until) {
		s.recent = documentView{}
	}
	if r.Action == "open" {
		s.pending = ""
		s.setAddress("")
		if r.Path != "" || pageLocation(s.recent.address) != pageLocation(r.URL) {
			return Page{}, false, nil
		}
		s.pending = s.recent.address
		s.setAddress(s.pending)
		return Page{URL: s.pending, Text: diag.Text(diag.BrowserReuse), Reused: true}, true, nil
	}
	if s.pending == "" {
		return Page{}, false, nil
	}
	address := s.pending
	limit := r.Limit
	if limit == 0 {
		limit = 2048
	}
	if r.View == "text" && (r.Selector == "" || r.Selector == "body") && s.recent.address == address && len(s.recent.text) <= limit {
		return Page{URL: address, Text: s.recent.text, Untrusted: true, Reused: true}, true, nil
	}
	// Acquire a fresh profile before live observations. Never send an interaction
	// to an unseen live document when the caller has only seen a cached view.
	if r.Interaction() && r.Action != "reload" {
		return Page{}, true, fault.Errorf(diag.BrowserStale)
	}
	s.pending = ""
	s.recent = documentView{}
	s.setAddress("")
	if err := s.start(ctx); err != nil {
		return Page{}, true, err
	}
	opened, err := s.invoke(ctx, "open", address)
	if err != nil {
		return Page{}, true, err
	}
	opened.Close()
	current, err := s.url(ctx)
	if err != nil {
		return Page{}, true, err
	}
	if r.Action == "reload" {
		return Page{URL: s.redact(current), Text: diag.Text(diag.BrowserActionCompleted)}, true, nil
	}
	return Page{}, false, nil
}
