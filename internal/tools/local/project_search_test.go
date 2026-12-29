// Purpose: Verify project search through both bundled engines and the local read boundary.
// Pattern: Native executor integration with a private TypeScript fixture.
// Usage: go test ./internal/tools/local -run TestProjectSearch
// Related: internal/tools/local/project_search.go, internal/tools/searchbin/search.go.
package local

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/keonho-kim/meca/internal/agent/tool"
	"github.com/keonho-kim/meca/internal/policy"
	"github.com/keonho-kim/meca/internal/redaction"
)

func TestProjectSearch(t *testing.T) {
	project, home := t.TempDir(), t.TempDir()
	var v redaction.Registry
	if err := v.Remember("provider-secret"); err != nil {
		t.Fatal(err)
	}
	private := filepath.Join(project, "state")
	e, err := NewExecutor(project, home, private, v.Redact, Options{RedactRange: v.RedactRange})
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	t.Setenv("PATH", t.TempDir())
	src := filepath.Join(project, "src")
	if err := os.Mkdir(src, 0700); err != nil {
		t.Fatal(err)
	}
	write := func(path, content string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write(filepath.Join(src, "app.ts"), `// fetch(mock)
const sample = "fetch(example)"
fetch(
  endpoint
)
// --flag[1] provider-secret
`)
	outside := filepath.Join(t.TempDir(), "outside.ts")
	write(outside, "fetch(outside)")
	if err := os.MkdirAll(private, 0700); err != nil {
		t.Fatal(err)
	}
	write(filepath.Join(private, "private.ts"), "fetch(private)")
	if err := os.Symlink(outside, filepath.Join(src, "link.ts")); err != nil {
		t.Fatal(err)
	}
	type result struct {
		Entries []struct {
			Path, Text string
			Line       int
		}
		Truncated bool
	}
	ctx := t.Context()
	search := func(args string) result {
		t.Helper()
		op, err := e.Prepare(t.Context(), policy.Directory, call("search_project", args))
		if err != nil {
			t.Fatal(err)
		}
		defer tool.Release(op)
		out, err := op.Execute(ctx)
		if err != nil || out.Failed || strings.Contains(string(out.Content), "provider-secret") {
			t.Fatal("search failed or returned protected text", err)
		}
		var got result
		if err := json.Unmarshal(out.Content, &got); err != nil || got.Entries == nil {
			t.Fatal("missing search entries", err)
		}
		return got
	}
	if got := search(`{"query":"fetch("}`); len(got.Entries) != 3 || got.Truncated {
		t.Fatalf("literal search crossed the project boundary or omitted matches: %+v", got)
	}
	if got := search(`{"query":"FETCH("}`); len(got.Entries) != 0 || got.Truncated {
		t.Fatal("unexpected case-insensitive match")
	}
	if got := search(`{"query":"--flag[1]","path":"src/app.ts"}`); len(got.Entries) != 1 || got.Entries[0].Line != 6 || !strings.Contains(got.Entries[0].Text, "[redacted]") {
		t.Fatal("literal flag-like query or credential masking failed")
	}
	got := search(`{"query":"fetch($$$ARGS)","path":"src","language":"ts"}`)
	if len(got.Entries) != 1 || got.Entries[0].Path != "src/app.ts" || got.Entries[0].Line != 3 || !strings.Contains(got.Entries[0].Text, "fetch") {
		t.Fatalf("expected only the actual call: %+v", got)
	}
	write(filepath.Join(src, "many.txt"), strings.Repeat("needle\n", 4096))
	if got := search(`{"query":"needle"}`); got.Truncated || len(got.Entries) != 4096 {
		t.Fatal("plentiful room should keep all matches")
	}
	ctx = tool.WithDecision(t.Context(), 2048, "")
	if got := search(`{"query":"needle"}`); !got.Truncated || len(got.Entries) == 0 {
		t.Fatal("incomplete results must be marked")
	}
	op, err := e.Prepare(t.Context(), policy.Directory, call("search_project", `{"query":"needle"}`))
	if err != nil {
		t.Fatal(err)
	}
	defer tool.Release(op)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := op.Execute(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled search returned %v", err)
	}
}
