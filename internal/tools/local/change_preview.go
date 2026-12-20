// Purpose: Prepare the redacted file diff and format notes shown with completed changes.
// Pattern: Pure presentation projection over frozen file contents.
// Usage: Native file preparation computes this preview before its one-shot write.
// Related: internal/tools/local/candidate.go, internal/tools/local/diff/diff.go.
package local

import (
	"bytes"
	"fmt"
	"unicode/utf8"

	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	"github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/tools/local/diff"
	"github.com/keonho-kim/meca/internal/tools/local/textformat"
)

func (op *fileOperation) preparePreview(before, after []byte) error {
	if !utf8.Valid(before) || !utf8.Valid(after) || bytes.IndexByte(before, 0) >= 0 || bytes.IndexByte(after, 0) >= 0 {
		return fault.Errorf(diag.LocalFileToolsRequireInspectableUTFTextBinary)
	}
	if op.original.exists && bytes.Equal(before, after) {
		op.preparation.Unchanged = true
		return nil
	}
	preview := diff.Preview(op.source.absolute, before, after, op.original.exists, true)
	op.preparation.Preview = op.executor.redact(preview)
	op.preparation.Diff = true
	oldEndings, newEndings := textformat.LineEndings(before), textformat.LineEndings(after)
	oldFinal, newFinal := bytes.HasSuffix(before, []byte("\n")), bytes.HasSuffix(after, []byte("\n"))
	if len(before) > 0 && len(after) > 0 && (oldEndings != newEndings || oldFinal != newFinal) {
		op.preparation.Preview += fmt.Sprintf("\nFile format: %s -> %s; final newline: %t -> %t\n", oldEndings, newEndings, oldFinal, newFinal)
	}
	return nil
}
