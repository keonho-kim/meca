// Purpose: Verify exact edits against current file contents.
// Pattern: Feature-level behavior tests.
// Usage: go test ./internal/tools/local.
// Related: internal/tools/local/prepare.go, internal/tools/local/textedit/patch.go, internal/tools/local/catalog.go.
package local

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	faults "github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/policy"
)

func TestEditFailureReasons(t *testing.T) {
	executor, root := testExecutor(t)
	path := filepath.Join(root, "a")
	if err := os.WriteFile(path, []byte("first\nmiddle\nlast\n"), 0600); err != nil {
		t.Fatal(err)
	}
	edit := observedEdit(t, executor, "a", 1, 3, "fixed\n")
	if err := os.WriteFile(path, []byte("first\nCHANGED\nlast\n"), 0600); err != nil {
		t.Fatal(err)
	}
	settings := policy.Directory
	_, err := executor.Prepare(context.Background(), settings, edit)
	failure := faults.FailureOf(err)
	if failure == nil || failure.Code != "text_not_found" {
		t.Fatalf("middle change accepted: %+v", failure)
	}
}

func TestExactEditUsesCurrentSource(t *testing.T) {
	e, root := testExecutor(t)
	if err := os.WriteFile(filepath.Join(root, "a"), []byte("first\nsecond\n"), 0600); err != nil {
		t.Fatal(err)
	}
	op, err := e.Prepare(context.Background(), policy.System, call("patch_file", `{"path":"a","diff":"@@\n-second\n+changed"}`))
	if err != nil {
		t.Fatal(err)
	}
	if _, err = op.Execute(context.Background()); err != nil {
		t.Fatal(err)
	}
	content, err := os.ReadFile(filepath.Join(root, "a"))
	if err != nil || string(content) != "first\nchanged\n" {
		t.Fatalf("%q %v", content, err)
	}
}
