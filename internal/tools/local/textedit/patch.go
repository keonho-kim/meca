// Purpose: Resolve independent line or text hunks against one immutable UTF-8 source.
// Pattern: Exact matching followed by a single allocation for the changed file.
// Usage: File preparation validates every hunk before any effect can be admitted.
// Related: internal/tools/local/candidate.go, internal/tools/local/textformat/format.go.
package textedit

import (
	"bytes"
	"cmp"
	"slices"
	"strings"

	"github.com/keonho-kim/meca/internal/agent/tool"
	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	"github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/tools/local/file"
	"github.com/keonho-kim/meca/internal/tools/local/textformat"
)

type hunk struct {
	start, end, oldLines, newLines int
	text                           string
	fragment                       bool
}

// Count overlapping matches too. Only an explicit fragment may start or
// end inside a line. Report positions without copying source into errors.
func uniqueAnchor(src, old []byte, fragment bool, number int) (int, error) {
	found := -1
	for offset := 0; offset < len(src); {
		pos := bytes.Index(src[offset:], old)
		if pos < 0 {
			break
		}
		at := offset + pos
		offset = at + 1
		if !fragment && at > 0 && src[at-1] != '\n' {
			nl := bytes.IndexByte(src[at:], '\n')
			if nl < 0 {
				break
			}
			offset = at + nl + 1
			continue
		}
		end := at + len(old)
		if !fragment && end < len(src) && src[end] != '\n' && !(src[end] == '\r' && end+1 < len(src) && src[end+1] == '\n') {
			continue
		}
		if found >= 0 {
			first := 1 + bytes.Count(src[:found], []byte("\n"))
			second := first + bytes.Count(src[found:at], []byte("\n"))
			return 0, &fault.Failure{Code: diag.AmbiguousText, Detail: diag.Text(diag.PatchAmbiguous, number, first, second), Next: diag.Text(diag.PatchRefine)}
		}
		found = at
	}
	if found < 0 {
		return 0, &fault.Failure{Code: diag.TextNotFound, Detail: diag.Text(diag.PatchAnchor, number), Next: diag.Text(diag.PatchRefine)}
	}
	return found, nil
}

func Patch(src []byte, delta string) ([]byte, []tool.LineChange, error) {
	if IsTail(delta) {
		result, err := appendLines(src, delta)
		return result, nil, err
	}
	sep := "\n"
	if textformat.LineEndings(src) == "crlf" {
		sep = "\r\n"
	}
	var hunks []hunk
	line := 1
	if delta == "" {
		return nil, nil, fault.New(diag.InvalidArgument, diag.PatchFormat, line)
	}
	for number := 1; delta != ""; number++ {
		header, rest, ok := strings.Cut(delta, "\n")
		header = strings.TrimSuffix(header, "\r")
		text := header == "@@ text"
		if !ok || (header != "@@" && !text) {
			return nil, nil, fault.New(diag.InvalidArgument, diag.PatchFormat, line)
		}
		headerLine := line
		line++
		delta = rest
		var before, after strings.Builder
		oldCount, newCount, context := 0, 0, 0
		for delta != "" {
			row, tail, _ := strings.Cut(delta, "\n")
			row = strings.TrimSuffix(row, "\r")
			if row == "@@" || row == "@@ text" {
				break
			}
			if row == "" || (text && strings.ContainsRune(row, '\r')) {
				return nil, nil, fault.New(diag.InvalidArgument, diag.PatchFormat, line)
			}
			if row[0] == ' ' {
				context++
			} else if row[0] != '+' && row[0] != '-' {
				return nil, nil, fault.New(diag.InvalidArgument, diag.PatchFormat, line)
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
			line++
			delta = tail
		}
		if text && context == oldCount && context == newCount {
			return nil, nil, fault.New(diag.InvalidArgument, diag.PatchFormat, headerLine)
		}
		// Require both sides without context so a truncated fragment cannot delete a line.
		if text && context == 0 && (!strings.HasPrefix(rest, "-") || newCount == 0) {
			return nil, nil, fault.New(diag.InvalidArgument, diag.PatchFormat, headerLine)
		}
		fragment := text && context == 0 && oldCount == 1 && newCount == 1
		old := strings.TrimSuffix(before.String(), sep)
		if strings.Trim(old, "\r\n") == "" {
			return nil, nil, fault.New(diag.InvalidArgument, diag.PatchFormat, headerLine)
		}
		// An identity replacement has no effect and needs no anchor.
		if before.String() == after.String() {
			continue
		}
		at, err := uniqueAnchor(src, []byte(old), fragment, number)
		if err != nil {
			return nil, nil, err
		}
		end := at + len(old)
		next := after.String()
		if fragment || end == len(src) {
			next = strings.TrimSuffix(next, sep)
		} else {
			if !bytes.HasPrefix(src[end:], []byte(sep)) {
				return nil, nil, fault.New(diag.InvalidArgument, diag.PatchFormat, headerLine)
			}
			end += len(sep)
		}
		hunks = append(hunks, hunk{start: at, end: end, oldLines: oldCount, newLines: newCount, text: next, fragment: fragment})
	}
	if len(hunks) == 0 {
		return src, nil, nil
	}
	// Resolve every anchor against the same source. The author need not
	// know the relative order of independent requests.
	slices.SortFunc(hunks, func(a, b hunk) int { return cmp.Compare(a.start, b.start) })
	size, from, line, shift := len(src), 0, 1, 0
	spans := make([]tool.LineChange, 0, len(hunks))
	for _, h := range hunks {
		if h.start < from {
			return nil, nil, fault.New(diag.InvalidArgument, diag.PatchOverlap)
		}
		line += bytes.Count(src[from:h.start], []byte("\n"))
		from = h.end
		size += len(h.text) - (h.end - h.start)
		// Disjoint fragments on one line affect a single preview range.
		if h.fragment && len(spans) > 0 && spans[len(spans)-1].OldEndLine == line {
			continue
		}
		span := tool.LineChange{OldStartLine: line, OldEndLine: line + h.oldLines - 1, Removed: h.newLines == 0}
		if h.newLines != 0 {
			span.NewStartLine = line + shift
			span.NewEndLine = line + shift + h.newLines - 1
		}
		spans = append(spans, span)
		if !h.fragment {
			shift += h.newLines - h.oldLines
			line += h.oldLines
		}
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
	last := &spans[len(spans)-1]
	if from == len(src) && !bytes.HasSuffix(src, []byte("\n")) && (last.Removed || hunks[len(hunks)-1].fragment && (len(out) == 0 || out[len(out)-1] == '\n')) {
		out = bytes.TrimSuffix(out, []byte(sep))
		last.Removed = true
		last.NewStartLine, last.NewEndLine = 0, 0
	}
	out, err := textformat.Preserve(src, out)
	return out, spans, err
}

// IsTail distinguishes an end-of-file addition from an anchored replacement.
func IsTail(diff string) bool {
	line, _, ok := strings.Cut(diff, "\n")
	return ok && strings.TrimSuffix(line, "\r") == "@@ EOF"
}

// Reuse the capacity reserved during capture. The preview still sees the original slice.
func appendLines(src []byte, delta string) ([]byte, error) {
	_, rest, _ := strings.Cut(delta, "\n")
	if rest == "" {
		return nil, fault.New(diag.InvalidArgument, diag.PatchFormat, 2)
	}
	sep := "\n"
	if textformat.LineEndings(src) == "crlf" {
		sep = "\r\n"
	}
	out := src
	if len(out) > 0 && out[len(out)-1] != '\n' {
		out = append(out, sep...)
	}
	n := 1
	for line := range strings.SplitSeq(strings.TrimSuffix(rest, "\n"), "\n") {
		n++
		if !strings.HasPrefix(line, "+") {
			return nil, fault.New(diag.InvalidArgument, diag.PatchFormat, n)
		}
		out = append(out, strings.TrimSuffix(line[1:], "\r")...)
		out = append(out, sep...)
	}
	return out, nil
}
