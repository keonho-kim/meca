// Purpose: Render read-only documents and reuse the last eligible view in the current session.
// Pattern: Session-owned rendered view with credential revision checks.
// Usage: WebFetch prepares the document. Live navigation replaces the view when interactivity is required.
// Related: internal/tools/browser/session.go, internal/tools/browser/chromium/render.go.
package browser

import (
	"context"
	"strings"
	"time"

	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	"github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/tools/browser/chromium"
	"github.com/keonho-kim/meca/internal/tools/browser/runtime"
	"github.com/keonho-kim/meca/internal/tools/browser/webfetch"
)

func (s *Session) PrepareDocument(input webfetch.Input) (webfetch.Request, error) {
	request, err := s.documents.Prepare(input)
	if err != nil {
		return webfetch.Request{}, err
	}
	if request.StartsDocument() && !runtime.ChromeAvailable(s.state) {
		return webfetch.Request{}, fault.New(diag.FailedPrecondition, diag.WebFetchBrowser)
	}
	return request, nil
}

func (s *Session) ReadDocument(ctx context.Context, request webfetch.Request) (webfetch.Page, error) {
	if s.documents == nil {
		return webfetch.Page{}, fault.New(diag.FailedPrecondition, diag.WebFetchDisabled)
	}
	select {
	case s.gate <- struct{}{}:
		defer func() { <-s.gate }()
	case <-ctx.Done():
		return webfetch.Page{}, ctx.Err()
	}
	if request.StartsDocument() && !runtime.ChromeAvailable(s.state) {
		return webfetch.Page{}, fault.New(diag.FailedPrecondition, diag.WebFetchBrowser)
	}
	var next documentView
	mask := s.maskVersion()
	page, err := s.documents.Read(ctx, request, func(ctx context.Context, address string, main chromium.Response, load chromium.LoadResource) (string, error) {
		next.address = address
		return s.engine.render(ctx, s.releaseBrowser != nil, s.state, address, main, load, &next.text)
	})
	if request.StartsDocument() {
		s.recent = documentView{}
		if err == nil && next.text != "" && next.address == page.URL && !strings.ContainsAny(next.address, "?#") && mask == s.maskVersion() {
			next.text = s.redact(next.text)
			next.mask = mask
			next.until = time.Now().Add(30 * time.Second)
			if len(next.text) <= 16384 {
				s.recent = next
			}
		}
	}
	return page, err
}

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
