// Purpose: Exercise bounded reads and stale edit protection.
// Pattern: Local executor integration.
// Usage: go test ./internal/tools/local -run TestNative.
// Related: internal/tools/local/inspection.go, internal/tools/local/prepare.go.
package local

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/keonho-kim/meca/internal/agent/tool"
	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	"github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/policy"
	"github.com/keonho-kim/meca/internal/redaction"
)

func TestNativeInspection(t *testing.T) {
	project, home := t.TempDir(), t.TempDir()
	v := new(redaction.Registry)
	if err := v.Remember("private-value"); err != nil {
		t.Fatal(err)
	}
	e, err := NewExecutor(project, home, filepath.Join(home, ".meca"), v.Redact, Options{RedactRange: v.RedactRange, RedactionVersion: v.RedactionVersion})
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	call := func(name, args string) string {
		t.Helper()
		op, err := e.Prepare(t.Context(), policy.System, tool.Call{Name: name, ID: "inspect", Arguments: json.RawMessage(args)})
		if err != nil {
			t.Fatal(err)
		}
		defer tool.Release(op)
		out, err := op.Execute(t.Context())
		if err != nil || out.Failed {
			t.Fatal(err, out.Summary)
		}
		return string(out.Content)
	}
	write := func(text string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(project, "file"), []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
	}
	for _, ending := range []string{"", "\n", "\r\n"} {
		write(strings.Repeat("prefix", 10000) + "\r\n둘 private-value\r\nthree" + ending)
		var tail filePage
		if err := json.Unmarshal([]byte(call("read_file", `{"path":"file","start_line":-2}`)), &tail); err != nil || !strings.HasPrefix(tail.Content, "둘 ") || !strings.HasSuffix(tail.Content, "three"+strings.TrimPrefix(ending, "\r")) || strings.Contains(tail.Content, "private-value") {
			t.Fatalf("ending=%q: %v %q", ending, err, tail.Content)
		}
	}
	write("one\n둘 private-value\nthree")
	for _, args := range []string{`{"path":"file","start_line":-2,"end_line":2}`, `{"path":"inventory","paths":["README.md"]}`, `{"path":"file","start_line":0}`, `{"path":"file","start_line":2,"cursor":"other"}`} {
		if _, err := e.Prepare(t.Context(), policy.System, tool.Call{ID: "ambiguous", Name: "read_file", Arguments: json.RawMessage(args)}); err == nil {
			t.Fatalf("accepted ambiguous read: %s", args)
		}
	}
	body := call("read_file", `{"path":"file","start_line":2,"end_line":2}`)
	if !strings.Contains(body, "둘 [redacted]") || !strings.Contains(call("read_file", `{"path":"absent"}`), `"missing"`) || strings.Contains(body, "three") {
		t.Fatal(body)
	}
	for _, args := range []string{`{}`, `{"path":""}`} {
		if listing := call("list_directory", args); !strings.Contains(listing, `"name":"file"`) || !strings.Contains(listing, `"path":"."`) {
			t.Fatalf("missing root file for %s", args)
		}
	}
	write(strings.Repeat("a", (128<<10)-4) + "private-value" + "끝")
	var page filePage
	if err := json.Unmarshal([]byte(call("read_file", `{"path":"file"}`)), &page); err != nil || page.Next == "" || !strings.HasSuffix(page.Content, "[redacted]") {
		t.Fatal("unsafe page", err)
	}
	next, _ := json.Marshal(map[string]any{"path": "file", "cursor": page.Next})
	if s := call("read_file", string(next)); strings.Contains(s, "value") || !strings.Contains(s, "끝") {
		t.Fatal(s)
	}
	write("updated")
	if got := call("read_file", string(next)); !strings.Contains(got, `"status":"changed"`) {
		t.Fatal("stale continuation", got)
	}
	edit, _ := json.Marshal(map[string]any{"path": "./file", "content": "bad"})
	if _, err := e.Prepare(t.Context(), policy.System, tool.Call{ID: "stale", Name: "write_file", Arguments: edit}); err == nil || fault.FailureOf(err).Code != diag.StaleTarget {
		t.Fatal("expected a stale write", err)
	}
	call("read_file", `{"path":"file"}`)
	if err := v.Remember("updated"); err != nil {
		t.Fatal(err)
	}
	if got := call("read_file", `{"path":"file"}`); strings.Contains(got, "updated") {
		t.Fatal("returned an earlier credential projection")
	}
	call("write_file", `{"path":"file","content":"fresh"}`)
	if got := call("read_file", `{"path":"file"}`); !strings.Contains(got, "fresh") {
		t.Fatal("lost the new file version")
	}
	if err := os.WriteFile(filepath.Join(project, "absent"), []byte("created elsewhere"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := e.Prepare(t.Context(), policy.System, tool.Call{ID: "create", Name: "write_file", Arguments: json.RawMessage(`{"path":"absent","content":"stale"}`)}); err == nil || fault.FailureOf(err).Code != diag.StaleTarget {
		t.Fatal("file appeared after read", err)
	}

	// A line can span pages, but the selected range still ends on that line.
	long := strings.Repeat("x", 128<<10+5) + "\n"
	write("before\n" + long + "after\n")
	var first, last filePage
	if err := json.Unmarshal([]byte(call("read_file", `{"path":"file","start_line":2,"end_line":2}`)), &first); err != nil || first.Next == "" {
		t.Fatal("missing continuation", err)
	}
	if err := json.Unmarshal([]byte(call("read_file", `{"path":"file","cursor":"`+first.Next+`"}`)), &last); err != nil || last.Next != "" || first.Content+last.Content != long {
		t.Fatal("range changed on continuation", err)
	}
	var listing struct {
		Next string `json:"next_cursor"`
	}
	if err := json.Unmarshal([]byte(call("list_directory", `{"limit":1}`)), &listing); err != nil || listing.Next == "" {
		t.Fatal("missing directory continuation", err)
	}
	more := `{"cursor":"` + listing.Next + `"}`
	if got := call("list_directory", more); !strings.Contains(got, `"name":"file"`) {
		t.Fatal("missing directory entry", got)
	}
	call("write_file", `{"path":"added","content":""}`)
	if got := call("list_directory", more); !strings.Contains(got, `"status":"changed"`) {
		t.Fatal("stale directory continuation", got)
	}
}

func TestPeersCheckReadRevisionAndMask(t *testing.T) {
	root, home := t.TempDir(), t.TempDir()
	v := new(redaction.Registry)
	ctx := WithTeamReads(t.Context())
	var peers [2]*Executor
	for i := range peers {
		e, err := NewExecutor(root, home, filepath.Join(home, ".meca"), v.Redact, Options{RedactRange: v.RedactRange, RedactionVersion: v.RedactionVersion})
		if err != nil {
			t.Fatal(err)
		}
		peers[i] = e
		defer e.Close()
	}
	write := func(body string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(root, "a"), []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	read := func(i int, want string) {
		t.Helper()
		op, err := peers[i].Prepare(ctx, policy.Directory, call("read_file", `{"path":"a"}`))
		if err != nil {
			t.Fatal(err)
		}
		defer tool.Release(op)
		result, err := op.Execute(ctx)
		var got filePage
		if err != nil || json.Unmarshal(result.Content, &got) != nil || got.Content != want {
			t.Fatal("stale or unmasked peer view", err)
		}
	}
	write("credential-in-file")
	read(0, "credential-in-file")
	read(1, "credential-in-file")
	if err := v.Remember("credential-in-file"); err != nil {
		t.Fatal(err)
	}
	read(1, "[redacted]")
	write("new")
	read(0, "new")
}
