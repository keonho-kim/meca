// Purpose: Verify browser observations have byte budgets, bounded retention and revision-safe Unicode pages.
// Pattern: Session artifact regression without browser processes.
// Usage: go test -race ./internal/tools/browser.
// Related: internal/tools/browser/results.go.
package browser

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/keonho-kim/meca/internal/agent/tool"
	"github.com/keonho-kim/meca/internal/tools/observation"
)

func TestBrowserPaginationReclaimsConsumedBlocks(t *testing.T) {
	s := New("", "", func(text string) string { return text }, nil, nil)
	s.work = t.TempDir()
	text := strings.Repeat("x界😀", 96<<10)
	raw, _ := json.Marshal(map[string]string{"text": text})
	first, err := s.store(raw, 0)
	if err != nil {
		t.Fatal(err)
	}
	out := strings.Builder{}
	out.WriteString(first.Text)
	larger, err := s.Run(tool.WithDecision(t.Context(), 128<<10, ""), Request{Cursor: first.NextCursor}, "")
	if err != nil || len(larger.Text) <= 16384 || len(larger.Text) > 128<<10 {
		t.Fatal("browser did not use available room", err)
	}
	out.WriteString(larger.Text)
	req := Request{Cursor: larger.NextCursor, Limit: 16381}
	for out.Len() < len(text)*9/10 {
		old := req
		p, err := s.Run(t.Context(), req, "")
		if err != nil || !utf8.ValidString(p.Text) || p.NextCursor == "" || p.NextCursor == req.Cursor {
			t.Fatal("bad page following a block boundary", p.NextCursor, req.Cursor, err)
		}
		out.WriteString(p.Text)
		req.Cursor = p.NextCursor
		if _, err := s.Run(t.Context(), old, ""); err == nil {
			t.Fatal("page replay succeeded")
		}
	}
	result := s.results[0]
	if len(text)-result.body.Retained() < out.Len()-observation.BlockBytes || result.body.Retained() > len(text)-out.Len()+observation.BlockBytes {
		t.Fatal("consumed bytes retained", result.body.Retained())
	}
	if _, err := os.Stat(filepath.Join(s.work, result.id, strconv.Itoa(len(first.Text)))); !os.IsNotExist(err) {
		t.Fatal("the first disk block still exists", err)
	}
	cursors, err := s.Cursors(t.Context())
	if err != nil || len(cursors) != 1 || cursors[0].Cursor != req.Cursor {
		t.Fatal("cursor diverged from committed page", cursors, err)
	}
	for req.Cursor != "" {
		p, err := s.Run(t.Context(), req, "")
		if err != nil {
			t.Fatal(err)
		}
		out.WriteString(p.Text)
		req.Cursor = p.NextCursor
	}
	cursors, err = s.Cursors(t.Context())
	if out.String() != text || err != nil || len(cursors) != 0 {
		t.Fatal("final page or cursor lifetime differs", len(cursors), err)
	}
}

func TestPagedObservations(t *testing.T) {
	s := New(t.TempDir(), t.TempDir(), func(text string) string { return strings.ReplaceAll(text, "secret", "masked") }, nil, nil)
	s.work = t.TempDir()
	s.setAddress("https://original.example/")
	raw, _ := json.Marshal(map[string]string{"text": strings.Repeat("界😀secret", 2000)})
	first, err := s.store(raw, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(first.Text) > 8192 || !utf8.ValidString(first.Text) || strings.Contains(first.Text, "secret") || first.NextCursor == "" {
		t.Fatal("invalid first page", first)
	}
	same, err := s.store(raw, 0)
	if err != nil || !same.Unchanged || same.Text != "" || same.id != first.id {
		t.Fatal("repeated observation copied its body", same, err)
	}
	s.setAddress("https://next.example/")
	out := first.Text
	cursor := first.NextCursor
	for cursor != "" {
		page, err := s.page(Request{Cursor: cursor, Limit: 31})
		if err != nil {
			t.Fatal(err)
		}
		if page.URL != "https://original.example/" {
			t.Fatal("result source changed after navigation", page.URL)
		}
		out += page.Text
		cursor = page.NextCursor
	}
	if out != strings.Repeat("界😀masked", 2000) {
		t.Fatal("paged body changed")
	}
	for i := range 20 {
		if _, err := s.store(json.RawMessage(fmt.Sprintf(`{"text":"new %d"}`, i)), 0); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.page(Request{Cursor: first.NextCursor}); err == nil {
		t.Fatal("expired result retained")
	}
	files, err := os.ReadDir(s.work)
	if err != nil || len(files) != 0 || len(s.results) != 16 {
		t.Fatal("unbounded artifacts", len(files), err)
	}
}

func TestCredentialRevisionExpiresObservation(t *testing.T) {
	version := 0
	s := New(t.TempDir(), t.TempDir(), func(text string) string {
		if version > 0 {
			return strings.ReplaceAll(text, "secret", "masked")
		}
		return text
	}, func() int { return version }, nil)

	s.work = t.TempDir()
	first, err := s.store(json.RawMessage(`{"text":"secret"}`), 4)
	if err != nil {
		t.Fatal(err)
	}
	if first.NextCursor == "" {
		t.Fatal("missing page")
	}
	version++
	if _, err := s.page(Request{Cursor: first.NextCursor}); err == nil {
		t.Fatal("old credential projection was delivered")
	}
	next, err := s.store(json.RawMessage(`{"text":"secret"}`), 0)
	if err != nil || next.Text != "masked" || next.id == first.id {
		t.Fatal(next, err)
	}
}

func TestObservationDeliveryBudget(t *testing.T) {
	s := New("", "", func(text string) string { return text }, nil, nil)
	s.work = t.TempDir()
	s.setAddress("https://local.example/")
	store := func(body string, limit int) Page {
		t.Helper()
		raw, err := json.Marshal(map[string]any{"snapshot": body, "refs": map[string]string{"fixture-internal": "fixture-only"}})
		if err != nil {
			t.Fatal(err)
		}
		p, err := s.store(raw, limit)
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	short := store("Ready", 0)
	encoded, err := json.Marshal(short)
	if err != nil {
		t.Fatal(err)
	}
	fields := map[string]any{}
	if err := json.Unmarshal(encoded, &fields); err != nil {
		t.Fatal(err)
	}
	if fields["content"] != "Ready" || fields["url"] != "https://local.example/" || fields["untrusted"] != true || fields["next_cursor"] != "" || fields["total_bytes"] != nil || strings.Contains(string(encoded), "fixture-only") {
		t.Fatal(string(encoded))
	}
	long := strings.Repeat("界", 5000)
	first := store(long, 0)
	if len(first.Text) > 2048 || first.NextCursor == "" {
		t.Fatal("invalid first page", len(first.Text), first.NextCursor)
	}
	unchanged := store(long, 0)
	if !unchanged.Unchanged || unchanged.id != first.id || unchanged.NextCursor != first.NextCursor {
		t.Fatal("lost earlier observation")
	}
	assembled := first.Text
	for page := first; page.NextCursor != ""; {
		var err error
		page, err = s.page(Request{Cursor: page.NextCursor})
		if err != nil {
			t.Fatal(err)
		}
		if len(page.Text) > 8192 {
			t.Fatal("unbounded continuation")
		}
		assembled += page.Text
	}
	if assembled != long {
		t.Fatal("missing original text")
	}
	explicit := store(long+"!", 4096)
	if len(explicit.Text) <= 2048 || len(explicit.Text) > 4096 {
		t.Fatal("ignored explicit first-page size")
	}
}

func TestObserveErrorsExcludesHelperMetadata(t *testing.T) {
	s := New("", "", func(text string) string { return text }, nil, nil)
	s.work = t.TempDir()
	errors := `[{"text":"bad","url":"fixture.js","line":3,"column":2}]`
	page, err := s.store(json.RawMessage(`{"errors":`+errors+`,"internal":"fixture-secret"}`), 0)
	if err != nil || page.Text != errors {
		t.Fatal(page, err)
	}
	if _, err := s.store(json.RawMessage(`{"internal":"fixture-secret"}`), 0); err == nil {
		t.Fatal("unexpected helper data published")
	}
}

func TestConsumePageOnce(t *testing.T) {
	s := New("", "", func(v string) string { return v }, nil, nil)
	s.work = t.TempDir()
	raw := json.RawMessage(`{"text":"abcd世界xy"}`)
	first, err := s.store(raw, 4)
	if err != nil || first.Text != "abcd" {
		t.Fatal(first, err)
	}
	read := Request{Cursor: first.NextCursor, Limit: 4}
	next, err := s.page(read)
	if err != nil || next.Text != "世" {
		t.Fatal(next, err)
	}
	if _, err := s.page(read); err == nil {
		t.Fatal("page delivered twice")
	}
	same, err := s.store(raw, 4)
	if err != nil || !same.Unchanged || same.NextCursor != next.NextCursor {
		t.Fatal("duplicate lost live cursor", same, err)
	}
	read.Cursor = next.NextCursor
	read.Limit = 8
	last, err := s.page(read)
	if err != nil || last.NextCursor != "" || last.Text != "界xy" {
		t.Fatal(last, err)
	}
	if _, err := s.page(read); err == nil {
		t.Fatal("read exhausted result")
	}
	files, err := os.ReadDir(s.work)
	if err != nil || len(files) != 0 {
		t.Fatal("retained body at EOF", files, err)
	}
	same, err = s.store(raw, 4)
	if err != nil || !same.Unchanged || same.NextCursor != "" {
		t.Fatal(same, err)
	}
}

func TestConcurrentContinuationHasOneConsumer(t *testing.T) {
	s := New("", "", func(text string) string { return text }, nil, nil)
	s.work = t.TempDir()
	first, err := s.store(json.RawMessage(`{"text":"abcdefgh"}`), 4)
	if err != nil {
		t.Fatal(err)
	}
	r := Request{Cursor: first.NextCursor}
	start := make(chan struct{})
	results := make(chan error, 2)
	for range 2 {
		go func() { <-start; _, err := s.Run(t.Context(), r, ""); results <- err }()
	}
	close(start)
	a, b := <-results, <-results
	if (a == nil) == (b == nil) {
		t.Fatal("expected exactly one delivery", a, b)
	}
}
