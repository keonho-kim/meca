// Purpose: Verify distant exact patches retain only affected lines and the final separator change.
// Pattern: Prepared operation with a real filesystem target and masked preview.
// Usage: go test ./internal/tools/local -run TestPatchPreviewOfUnterminatedTail.
// Related: internal/tools/local/change_preview.go.
package local

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/keonho-kim/meca/internal/policy"
)

func TestPatchPreviewOfUnterminatedTail(t *testing.T) {
	e, root := testExecutor(t)
	e.redact = func(text string) string { return strings.ReplaceAll(text, "secret", "[masked]") }
	path := filepath.Join(root, "note")
	gap := strings.Repeat("same\n", 70000)
	before := "first\n" + gap + "keep secret\nlast"
	if err := os.WriteFile(path, []byte(before), 0600); err != nil {
		t.Fatal(err)
	}
	op, err := e.Prepare(t.Context(), policy.Directory, call("patch_file", `{"path":"note","diff":"@@\n-last\n@@\n-first\n+new"}`))
	if err != nil {
		t.Fatal(err)
	}
	preview := op.Preparation().Preview
	if strings.Contains(preview, "same") || strings.Contains(preview, "secret") ||
		!strings.Contains(preview, "-first\n+new\n") || !strings.Contains(preview, "-last\n\\ No newline at end of file\n+keep [masked]\n\\ No newline at end of file") {
		t.Fatal("preview repeated unchanged lines or lost the masked EOF change")
	}
	if _, err = op.Execute(t.Context()); err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(path); err != nil || string(got) != "new\n"+gap+"keep secret" {
		t.Fatal("unexpected published text", err)
	}
}
