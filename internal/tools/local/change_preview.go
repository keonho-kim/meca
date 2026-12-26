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
		preview = op.patchPreview()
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

// The verified hunks already describe the changes. Do not diff the
// intervening unchanged file again or allocate an array for all its lines.
func (op *fileOperation) patchPreview() string {
	var out strings.Builder
	fmt.Fprintf(&out, "--- %s\n+++ %s\n", op.source.absolute, op.source.absolute)
	index, shift := 0, 0
	for line := range strings.SplitSeq(strings.TrimSuffix(op.input.Content, "\n"), "\n") {
		if strings.TrimSuffix(line, "\r") != "@@" {
			out.WriteString(line)
			out.WriteByte('\n')
			continue
		}
		span := op.editSpans[index]
		index++
		old := span.OldEndLine - span.OldStartLine + 1
		start, count := span.NewStartLine, span.NewEndLine-span.NewStartLine+1
		if span.Removed {
			start, count = span.OldStartLine+shift-1, 0
		}
		fmt.Fprintf(&out, "@@ -%d,%d +%d,%d @@\n", span.OldStartLine, old, start, count)
		shift += count - old
	}
	return out.String()
}
