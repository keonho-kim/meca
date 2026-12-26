// Purpose: Prepare the redacted file diff and format notes shown with completed changes.
// Pattern: Pure presentation projection over frozen file contents.
// Usage: Native file preparation computes this preview before its one-shot write.
// Related: internal/tools/local/candidate.go, internal/tools/local/diff/diff.go.
package local

import (
	"bytes"
	"fmt"
	"strings"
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
	var preview string
	if op.spec.Name == "patch_file" && len(op.editSpans) > 0 && bytes.HasSuffix(before, []byte("\n")) {
		preview = op.patchPreview(before, after)
	} else {
		preview = diff.Preview(op.source.absolute, before, after, op.original.exists, true)
	}
	op.preparation.Preview = op.executor.redact(preview)
	op.preparation.Diff = true
	oldEndings, newEndings := textformat.LineEndings(before), textformat.LineEndings(after)
	oldFinal, newFinal := bytes.HasSuffix(before, []byte("\n")), bytes.HasSuffix(after, []byte("\n"))
	if len(before) > 0 && len(after) > 0 && (oldEndings != newEndings || oldFinal != newFinal) {
		op.preparation.Preview += fmt.Sprintf("\nFile format: %s -> %s; final newline: %t -> %t\n", oldEndings, newEndings, oldFinal, newFinal)
	}
	return nil
}

// Resolved spans are in source order. The submitted hunks may be out of
// order, include no-ops, or replace several fragments of the same line.
func (op *fileOperation) patchPreview(before, after []byte) string {
	var out strings.Builder
	fmt.Fprintf(&out, "--- %s\n+++ %s\n", op.source.absolute, op.source.absolute)
	oldLine, newLine := 1, 1
	for _, span := range op.editSpans {
		skip := span.OldStartLine - oldLine
		before = previewLines(nil, before, skip, 0)
		after = previewLines(nil, after, skip, 0)
		old := span.OldEndLine - span.OldStartLine + 1
		start, count := span.NewStartLine, span.NewEndLine-span.NewStartLine+1
		if span.Removed {
			start, count = newLine+skip-1, 0
		}
		fmt.Fprintf(&out, "@@ -%d,%d +%d,%d @@\n", span.OldStartLine, old, start, count)
		before = previewLines(&out, before, old, '-')
		after = previewLines(&out, after, count, '+')
		oldLine += skip + old
		newLine += skip + count
	}
	return out.String()
}

// The span path is only used for files with a final newline. Scan forward
// without allocating a line index or re-diffing unrelated content.
func previewLines(out *strings.Builder, data []byte, count int, prefix byte) []byte {
	for range count {
		line, rest, _ := bytes.Cut(data, []byte("\n"))
		if out != nil {
			out.WriteByte(prefix)
			out.Write(bytes.TrimSuffix(line, []byte("\r")))
			out.WriteByte('\n')
		}
		data = rest
	}
	return data
}
