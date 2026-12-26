// Purpose: Verify format metadata and frozen file previews match the bytes written.
// Pattern: File tool integration contract tests.
// Usage: go test ./internal/tools/local -run TestFormat.
// Related: internal/tools/local/candidate.go, internal/tools/local/textedit/patch.go.
package local

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/keonho-kim/meca/internal/policy"
)

func TestFormatLastLineIsPreservedBeforeExecution(t *testing.T) {
	executor, root := testExecutor(t)
	path := filepath.Join(root, "a")
	if err := os.WriteFile(path, []byte("old\r\n"), 0600); err != nil {
		t.Fatal(err)
	}
	edit := observedEdit(t, executor, "a", 1, 1, "new")
	op, err := executor.Prepare(context.Background(), policy.Directory, edit)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := op.Execute(context.Background()); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(path)
	if err != nil || string(got) != "new\r\n" {
		t.Fatalf("%q %v", got, err)
	}
}
func TestWritePublishesExactContent(t *testing.T) {
	executor, root := testExecutor(t)
	path := filepath.Join(root, "a")
	if err := os.WriteFile(path, []byte("old"), 0600); err != nil {
		t.Fatal(err)
	}
	settings := policy.Directory
	op, err := executor.Prepare(t.Context(), settings, call("write_file", `{"path":"a","content":"new\n"}`))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(op.Preparation().Preview, "final newline: false -> true") {
		t.Fatal("format change missing from preview")
	}
	if _, err := op.Execute(context.Background()); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(path)
	if err != nil || string(got) != "new\n" {
		t.Fatalf("%q %v", got, err)
	}
	for _, tc := range []struct {
		content           string
		changed           bool
		lines, characters int
	}{
		{"new\n", false, 1, 4},
		{"한 줄\r\n🌙", true, 2, 6},
		{"one\r\ntwo\r\n", true, 2, 10},
		{"", true, 0, 0},
	} {
		content := tc.content
		body, _ := json.Marshal(map[string]string{"path": "a", "content": content})
		op, err := executor.Prepare(t.Context(), settings, call("write_file", string(body)))
		if err != nil {
			t.Fatal(err)
		}
		result, err := op.Execute(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		var receipt struct {
			Changed    bool
			Lines      *int `json:"line_count"`
			Characters *int
		}
		if err := json.Unmarshal(result.Content, &receipt); err != nil || receipt.Changed != tc.changed ||
			receipt.Lines == nil || *receipt.Lines != tc.lines || receipt.Characters == nil || *receipt.Characters != tc.characters {
			t.Fatalf("incorrect text receipt: %s %v", result.Content, err)
		}
		if b, err := os.ReadFile(path); err != nil || string(b) != content {
			t.Fatal(string(b), err)
		}
	}
}

func TestPreviewUsesPublishedPatchOrder(t *testing.T) {
	executor, root := testExecutor(t)
	path := filepath.Join(root, "note")
	if err := os.WriteFile(path, []byte("A\nstay\nblue sky\n"), 0600); err != nil {
		t.Fatal(err)
	}
	args, _ := json.Marshal(map[string]string{"path": "note", "diff": "@@ text\n-sky\n+water\n@@\n-stay\n+stay\n@@\n-A\n+a\n+b\n@@ text\n-blue\n+clear"})
	op, err := executor.Prepare(t.Context(), policy.Directory, call("patch_file", string(args)))
	if err != nil {
		t.Fatal(err)
	}
	preview := op.Preparation().Preview
	if !strings.Contains(preview, "@@ -1,1 +1,2 @@\n-A\n+a\n+b\n@@ -3,1 +4,1 @@\n-blue sky\n+clear water\n") {
		t.Fatal(preview)
	}
	if _, err := op.Execute(t.Context()); err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(path); err != nil || string(got) != "a\nb\nstay\nclear water\n" {
		t.Fatal(string(got), err)
	}
}
