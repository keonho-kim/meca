// Purpose: Keep bounded browser observations on disk and return revision-bound UTF-8 pages.
// Pattern: Session-owned artifact window with exact page receipts.
// Usage: Browser inspection stores one redacted observation; subsequent calls use the current cursor.
// Related: internal/tools/browser/session.go, internal/tools/browser/capture.go.
package browser

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"io"
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf8"

	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	"github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/processmemory"
	"github.com/keonho-kim/meca/internal/tools/observation"
)

const (
	maxResults       = 16
	maxRetainedBytes = 32 << 20
)

type Page struct {
	Reused     bool   `json:"reused,omitempty"`
	Unchanged  bool   `json:"unchanged,omitempty"`
	URL        string `json:"url,omitempty"`
	Text       string `json:"content,omitempty"`
	id         string
	NextCursor string `json:"next_cursor"`
	Untrusted  bool   `json:"untrusted,omitempty"`
	Image      []byte `json:"-"`
	memory     *processmemory.PayloadLease
}

// Close releases the image handoff reservation after the caller consumes it.
func (p *Page) Close() {
	if p.memory != nil {
		p.memory.Close()
		p.memory = nil
	}
	p.Image = nil
}

type storedResult struct {
	rawDigest, revision [32]byte
	id, url             string
	body                observation.Body
	mask                int
}

func (s *Session) store(raw json.RawMessage, limit int) (Page, error) {
	memory := processmemory.NewPayloadLease()
	defer memory.Close()
	mask := s.maskVersion()
	address := s.redact(s.Current())
	rawDigest := sha256.Sum256(raw)
	for _, old := range s.results {
		if old.rawDigest == rawDigest && old.url == address && old.mask == mask {
			if mask != s.maskVersion() {
				return Page{}, fault.Errorf(diag.BrowserResult)
			}
			return old.unchanged(), nil
		}
	}
	if err := memory.Resize(len(raw) * 4); err != nil {
		return Page{}, err
	}
	var object struct {
		Snapshot *string         `json:"snapshot"`
		Text     *string         `json:"text"`
		Errors   json.RawMessage `json:"errors"`
	}
	if err := json.Unmarshal(raw, &object); err != nil {
		return Page{}, err
	}
	var text string
	if object.Snapshot != nil {
		text = *object.Snapshot
	} else if object.Text != nil {
		text = *object.Text
	} else if len(object.Errors) > 0 && object.Errors[0] == '[' {
		text = string(object.Errors)
	} else {
		return Page{}, fault.Errorf(diag.BrowserFailed, diag.Text(diag.BrowserInvalidResponse))
	}
	return s.storeText(text, address, mask, rawDigest, limit)
}

func (s *Session) storeText(text, address string, mask int, rawDigest [32]byte, limit int) (Page, error) {
	if p := s.preview; p != nil {
		text = strings.ReplaceAll(text, p.prefix, s.visibleURL(p.prefix))
	}
	text = s.redact(text)
	if mask != s.maskVersion() {
		return Page{}, fault.Errorf(diag.BrowserResult)
	}
	if !utf8.ValidString(text) || len(text) > maxCapture {
		return Page{}, fault.Errorf(diag.BrowserLimit)
	}
	hash := sha256.New()
	var chunk [32 << 10]byte
	reader := strings.NewReader(text)
	if _, err := io.CopyBuffer(hash, readerOnly{reader}, chunk[:]); err != nil {
		return Page{}, err
	}
	var revision [32]byte
	hash.Sum(revision[:0])
	for i, old := range s.results {
		if old.revision == revision && old.url == address && old.mask == mask {
			if mask != s.maskVersion() {
				return Page{}, fault.Errorf(diag.BrowserResult)
			}
			s.results[i].rawDigest = rawDigest
			return old.unchanged(), nil
		}
	}
	if limit == 0 {
		limit = 2 << 10
	}
	end := observation.End(text, limit)
	id := "result_" + rand.Text()
	result := storedResult{rawDigest: rawDigest, id: id, revision: revision, url: address, mask: mask}
	retained := len(text) - end
	for _, item := range s.results {
		retained += item.body.Retained()
	}
	for len(s.results) > 0 && (len(s.results) >= maxResults || retained > maxRetainedBytes) {
		old := &s.results[0]
		retained -= old.body.Retained()
		if err := old.body.Discard(); err != nil {
			return Page{}, err
		}
		s.results = slices.Delete(s.results, 0, 1)
	}
	body, err := observation.Store(filepath.Join(s.work, id), text, end)
	if err != nil {
		return Page{}, err
	}
	result.body = body
	if mask != s.maskVersion() {
		return Page{}, errors.Join(fault.Errorf(diag.BrowserResult), result.body.Discard())
	}
	s.results = append(s.results, result)
	// Never pin a multi-megabyte observation through its small first page.
	if end < len(text) {
		text = strings.Clone(text[:end])
	}
	return result.receipt(text), nil
}

type readerOnly struct{ io.Reader }
