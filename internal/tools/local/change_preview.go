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
	if len(op.editSpans) > 0 {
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
		same, _ := firstLines(before, skip)
		old := span.OldEndLine - span.OldStartLine + 1
		count := 0
		if !span.Removed {
			count = span.NewEndLine - span.NewStartLine + 1
		}
		// Removing an unterminated tail also removes the preceding
		// separator. Include that changed line in the displayed hunk.
		if len(same) > len(after) {
			same = same[:bytes.LastIndexByte(same[:len(same)-1], '\n')+1]
			skip--
			old++
			count++
		}
		// Both versions share the gap. Walk it only once.
		var removed, added []byte
		removed, before = firstLines(before[len(same):], old)
		added, after = firstLines(after[len(same):], count)
		start := newLine + skip
		if len(added) == 0 {
			start--
			count = 0
		}
		fmt.Fprintf(&out, "@@ -%d,%d +%d,%d @@\n", oldLine+skip, old, start, count)
		out.Grow(len(removed) + len(added) + old + count)
		previewLines(&out, removed, '-')
		previewLines(&out, added, '+')
		oldLine += skip + old
		newLine += skip + count
	}
	return out.String()
}

// Count separators in expanding blocks. Narrow the block that holds
// the boundary and find the final LF.
func firstLines(data []byte, count int) ([]byte, []byte) {
	end := 0
	step := count
	for count > 1 && end < len(data) {
		step = min(step, len(data)-end)
		n := bytes.Count(data[end:end+step], []byte{'\n'})
		if n >= count {
			step /= 2
			continue
		}
		end += step
		count -= n
		step *= 2
	}
	for range count {
		n := bytes.IndexByte(data[end:], '\n')
		if n < 0 {
			return data, nil
		}
		end += n + 1
	}
	return data[:end], data[end:]
}

func previewLines(out *strings.Builder, data []byte, prefix byte) {
	for len(data) > 0 {
		line, rest, terminated := bytes.Cut(data, []byte("\n"))
		if terminated {
			line = bytes.TrimSuffix(line, []byte("\r"))
		}
		out.WriteByte(prefix)
		if bytes.IndexByte(line, '\r') >= 0 {
			out.WriteString(strings.ReplaceAll(string(line), "\r", "\\r"))
		} else {
			out.Write(line)
		}
		out.WriteByte('\n')
		if !terminated {
			out.WriteString("\\ No newline at end of file\n")
		}
		data = rest
	}
}
