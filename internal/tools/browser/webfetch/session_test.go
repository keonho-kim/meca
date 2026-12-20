// Purpose: Verify page budgets, Unicode continuations and temporary artifact ownership.
// Pattern: Single-fetch loopback document with observable cursor and disk state.
// Usage: go test ./internal/tools/browser/webfetch -run TestForwardOnlyDocument.
// Related: internal/tools/browser/webfetch/documents.go, internal/tools/observation/body.go.
package webfetch

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"unicode/utf8"

	toolapi "github.com/keonho-kim/meca/internal/agent/tool"
)

func TestForwardOnlyDocument(t *testing.T) {
	original := strings.Repeat("가😀나\\\n", 24<<10)
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		w.Header().Set("Content-Type", "text/markdown; charset=utf-8")
		io.WriteString(w, original)
	}))
	defer server.Close()
	client := NewClient()
	session := NewDocuments(client, t.TempDir(), func(s string) string { return s }, nil)
	input := mustPrepare(t, session, Input{URL: server.URL})
	if _, err := session.Read(toolapi.WithWebFetchDecision(t.Context(), 0, server.URL), input, staticHTML); err == nil || requests.Load() != 0 {
		t.Fatal("a page without context budget initiated a fetch")
	}
	ctx := toolapi.WithWebFetchDecision(t.Context(), 1024, server.URL)
	first, err := session.Read(ctx, input, staticHTML)
	if err != nil || first.NextCursor == "" || !utf8.ValidString(first.Text) {
		t.Fatalf("first = %+v, err = %v", first, err)
	}
	encoded, err := json.Marshal(first)
	if err != nil || len(encoded) > 1024 {
		t.Fatalf("tool content exceeded allowance: %d, %v", len(encoded), err)
	}
	var body strings.Builder
	body.WriteString(first.Text)
	next := first.NextCursor
	dead := mustPrepare(t, session, Input{Cursor: next})
	if _, err := session.Read(toolapi.WithWebFetchDecision(t.Context(), 0, server.URL), dead, staticHTML); err == nil {
		t.Fatal("consumed existing cursor without context budget")
	}
	for next != "" {
		request := mustPrepare(t, session, Input{Cursor: next})
		page, err := session.Read(t.Context(), request, staticHTML)
		if err != nil || !utf8.ValidString(page.Text) || page.NextCursor == next {
			t.Fatalf("page at %s: %v", next, err)
		}
		next = page.NextCursor
		body.WriteString(page.Text)
	}
	if body.String() != strings.TrimSpace(original) || requests.Load() != 1 {
		t.Fatal("forward pages lost bytes or downloaded the document again")
	}
	if _, err := session.Read(t.Context(), dead, staticHTML); err == nil {
		t.Fatal("replayed a consumed cursor")
	}
	files, err := os.ReadDir(session.work)
	if err != nil || len(files) != 0 {
		t.Fatalf("completed document left %d files: %v", len(files), err)
	}
	first, err = session.Read(ctx, input, staticHTML)
	if err != nil || first.NextCursor == "" {
		t.Fatal("fixture did not produce a pending document")
	}
	if err := session.Close(); err != nil {
		t.Fatal(err)
	}
	cursors := session.Cursors()
	if len(cursors) != 0 {
		t.Fatalf("request cleanup kept cursors: %v", cursors)
	}
}
