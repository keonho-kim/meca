// Purpose: Verify format metadata and frozen file previews match the bytes written.
// Pattern: File tool integration contract tests.
// Usage: go test ./internal/tools/local -run "TestWrite|TestPatchPreview".
// Related: internal/tools/local/candidate.go, internal/tools/local/textedit/patch.go.
package local

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/keonho-kim/meca/internal/policy"
)

func TestWritePublishesExactContent(t *testing.T) {
	executor, root := testExecutor(t)
	path := filepath.Join(root, "a")
	if err := os.WriteFile(path, []byte("old"), 0600); err != nil {
		t.Fatal(err)
	}
	for i, tc := range []struct {
		content           string
		changed           bool
		lines, characters int
	}{
		{"new\n", true, 1, 4},
		{"new\n", false, 1, 4},
		{"한 줄\r\n🌙", true, 2, 6},
		{"", true, 0, 0},
	} {
		content := tc.content
		body, _ := json.Marshal(map[string]string{"path": "a", "content": content})
		op, err := executor.Prepare(t.Context(), policy.Directory, call("write_file", string(body)))
		if err != nil {
			t.Fatal(err)
		}
		if i == 0 && !strings.Contains(op.Preparation().Preview, "final newline: false -> true") {
			t.Fatal("format change missing from preview")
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

func TestPatchPreviewMatchesPublishedText(t *testing.T) {
	executor, root := testExecutor(t)
	executor.redact = func(text string) string { return strings.ReplaceAll(text, "secret", "[masked]") }
	path := filepath.Join(root, "note")
	if err := os.WriteFile(path, []byte("A\r\nstay\r\nblue sky\r\nkeep secret\r\nlast"), 0600); err != nil {
		t.Fatal(err)
	}
	// The edits arrive out of order. Removing the last line moves the unterminated tail.
	diff := "@@\n-last\n@@ text\n-sky\n+water\n@@\n-A\n+a\n+b\n@@ text\n-blue\n+clear"
	args, _ := json.Marshal(map[string]string{"path": "note", "diff": diff})
	op, err := executor.Prepare(t.Context(), policy.Directory, call("patch_file", string(args)))
	if err != nil {
		t.Fatal(err)
	}
	preview := op.Preparation().Preview
	if strings.Contains(preview, "secret") || strings.Contains(preview, "stay") {
		t.Fatal("unexpected preview", preview)
	}
	for _, change := range []string{"-A\n+a\n+b", "-blue sky\n+clear water", "-last", "+keep [masked]", "No newline at end of file"} {
		var found bool
		_, preview, found = strings.Cut(preview, change)
		if !found {
			t.Fatalf("missing or out-of-order %q in %s", change, op.Preparation().Preview)
		}
	}
	if _, err = op.Execute(t.Context()); err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(path); err != nil || string(got) != "a\r\nb\r\nstay\r\nclear water\r\nkeep secret" {
		t.Fatalf("%q %v", got, err)
	}
}
