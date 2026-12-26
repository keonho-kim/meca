// Purpose: Resolve ordered line hunks against one immutable UTF-8 source.
// Pattern: Exact matching followed by a single allocation for the changed file.
// Usage: File preparation validates every hunk before any effect can be admitted.
// Related: internal/tools/local/candidate.go, internal/tools/local/textedit/edit.go.
package textedit

import (
	"bytes"
	"strings"

	"github.com/keonho-kim/meca/internal/agent/tool"
	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	"github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/tools/local/file"
	"github.com/keonho-kim/meca/internal/tools/local/textformat"
)

type hunk struct {
	start, end int
	text       string
}

// Match entire lines, including a possible unterminated final line. Count
// overlapping matches too. An unanchored insertion has no safe destination.
func uniqueLines(src, old []byte) (int, error) {
	found := -1
	for offset := 0; offset < len(src); {
		pos := bytes.Index(src[offset:], old)
		if pos < 0 {
			break
		}
		at := offset + pos
		offset = at + 1
		if at > 0 && src[at-1] != '\n' {
			nl := bytes.IndexByte(src[at:], '\n')
			if nl < 0 {
				break
			}
			offset = at + nl + 1
			continue
		}
		end := at + len(old)
		if end < len(src) && src[end] != '\n' && !(src[end] == '\r' && end+1 < len(src) && src[end+1] == '\n') {
			continue
		}
		if found >= 0 {
			return 0, fault.New(diag.AmbiguousText, diag.PatchAnchor)
		}
		found = at
	}
	if found < 0 {
		return 0, fault.New(diag.TextNotFound, diag.PatchAnchor)
	}
	return found, nil
}

func Patch(src []byte, delta string) ([]byte, []tool.LineChange, error) {
	sep := "\n"
	if textformat.LineEndings(src) == "crlf" {
		sep = "\r\n"
	}
	var hunks []hunk
	var spans []tool.LineChange
	size, from, line, shift := len(src), 0, 1, 0
	invalid := fault.New(diag.InvalidArgument, diag.PatchFormat)
	for delta != "" {
		header, rest, ok := strings.Cut(delta, "\n")
		if !ok || strings.TrimSuffix(header, "\r") != "@@" {
			return nil, nil, invalid
		}
		delta = rest
		var before, after strings.Builder
		oldCount, newCount := 0, 0
		for delta != "" {
			row, tail, _ := strings.Cut(delta, "\n")
			row = strings.TrimSuffix(row, "\r")
			if row == "@@" {
				break
			}
			if row == "" || (row[0] != ' ' && row[0] != '+' && row[0] != '-') {
				return nil, nil, invalid
			}
			if row[0] != '+' {
				before.WriteString(row[1:])
				before.WriteString(sep)
				oldCount++
			}
			if row[0] != '-' {
				after.WriteString(row[1:])
				after.WriteString(sep)
				newCount++
			}
			delta = tail
		}
		old := strings.TrimSuffix(before.String(), sep)
		if strings.Trim(old, "\r\n") == "" || before.String() == after.String() {
			return nil, nil, invalid
		}
		at, err := uniqueLines(src, []byte(old))
		if err != nil {
			return nil, nil, err
		}
		if at < from {
			return nil, nil, invalid
		}
		end := at + len(old)
		next := after.String()
		if end == len(src) {
			next = strings.TrimSuffix(next, sep)

		} else {
			if !bytes.HasPrefix(src[end:], []byte(sep)) {
				return nil, nil, invalid
			}
			end += len(sep)
		}
		line += bytes.Count(src[from:at], []byte("\n"))
		span := tool.LineChange{OldStartLine: line, OldEndLine: line + oldCount - 1, Removed: newCount == 0}
		if newCount != 0 {
			span.NewStartLine = line + shift
			span.NewEndLine = line + shift + newCount - 1
		}
		spans = append(spans, span)
		hunks = append(hunks, hunk{at, end, next})
		size += len(next) - (end - at)
		line += oldCount
		shift += newCount - oldCount
		from = end
	}
	if len(hunks) == 0 {
		return nil, nil, invalid
	}
	if size > file.MaxBytes {
		return nil, nil, fault.Errorf(diag.LocalFileExceedsModificationSizeLimit)
	}
	out := make([]byte, 0, size)
	from = 0
	for _, h := range hunks {
		out = append(out, src[from:h.start]...)
		out = append(out, h.text...)
		from = h.end
	}
	out = append(out, src[from:]...)
	// Removing the last unterminated line also removes its preceding
	// separator so that the resulting file keeps the original EOF style.
	if spans[len(spans)-1].Removed && from == len(src) && !bytes.HasSuffix(src, []byte("\n")) {
		out = bytes.TrimSuffix(out, []byte(sep))
	}
	out, err := textformat.Preserve(src, out)
	return out, spans, err
}
