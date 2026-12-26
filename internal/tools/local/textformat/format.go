// Purpose: Preserve existing EOF and newline conventions before a change candidate is frozen.
// Pattern: Local newline handling for an exact edit.
// Usage: Exact-text edits call Preserve to keep newline and EOF conventions.
// Related: internal/tools/local/candidate.go, internal/tools/local/textedit/patch.go.
package textformat

import (
	"bytes"

	diagcatalog "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	faults "github.com/keonho-kim/meca/internal/diagnostics/fault"
)

func LineEndings(body []byte) string {
	if bytes.IndexByte(body, '\n') < 0 {
		return "none"
	}
	if bytes.IndexByte(body, '\r') < 0 {
		return "lf"
	}
	// Only the byte immediately preceding an LF determines its style.
	crlf, lf := false, false
	for i, b := range body {
		if b != '\n' {
			continue
		}
		if i > 0 && body[i-1] == '\r' {
			crlf = true
		} else {
			lf = true
		}
		if crlf && lf {
			return "mixed"
		}
	}
	if crlf {
		return "crlf"
	}
	return "lf"
}

// Preserve only appends a missing terminator; it never trims blanks or normalizes a whole file.
func Preserve(before, after []byte) ([]byte, error) {
	if len(before) == 0 || len(after) == 0 {
		return after, nil
	}
	previous := bytes.HasSuffix(before, []byte("\n"))
	next := bytes.HasSuffix(after, []byte("\n"))
	if !previous && next {
		return nil, faults.Errorf(diagcatalog.TextformatFormatChangeExistingFileHasNoFinal)
	}
	if previous && !next {
		ending := []byte("\n")
		if bytes.HasSuffix(before, []byte("\r\n")) {
			ending = []byte("\r\n")
		}
		after = append(bytes.Clone(after), ending...)
	}
	oldStyle, newStyle := LineEndings(before), LineEndings(after)
	if oldStyle != "none" && newStyle != "none" && oldStyle != newStyle {
		return nil, faults.Errorf(diagcatalog.TextformatFormatChangeNewlineConventionWouldChangeFrom, oldStyle, newStyle)
	}
	return after, nil
}
