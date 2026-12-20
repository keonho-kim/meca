// Purpose: Resolve exact-text edits against the current source.
// Pattern: Pure exact-text matching.
// Usage: File preparation resolves the exact match before freezing any file mutation.
// Related: internal/tools/local/textformat/format.go, internal/tools/local/candidate.go.
package textedit

import (
	"bytes"
	"github.com/keonho-kim/meca/internal/redaction"
	"strings"
	"unicode/utf8"

	"github.com/keonho-kim/meca/internal/agent/tool"
	diagcatalog "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	faults "github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/tools/local/textformat"
)

func Replace(path string, current []byte, oldText, newText string, mask func(string, int, int) (string, error)) ([]byte, []tool.LineChange, error) {
	if oldText == "" || !utf8.ValidString(oldText) || !utf8.ValidString(newText) {
		return nil, nil, faults.Errorf(diagcatalog.TexteditOldTextMustBeNonemptyAndBoth)
	}
	start := bytes.Index(current, []byte(oldText))
	if start < 0 {
		next := diagcatalog.Text(diagcatalog.TexteditReadTheAffectedSourceAndProvideIts)
		// Locate a unique first line for rereading. Never use an approximate edit.
		if line, _, ok := strings.Cut(oldText, "\n"); ok && len(line) > 0 {
			anchor := []byte(line + "\n")
			if i := bytes.Index(current, anchor); i >= 0 && (i == 0 || current[i-1] == '\n') && !bytes.Contains(current[i+len(anchor):], anchor) {
				next = diagcatalog.Text(diagcatalog.EditFirstLine, 1+bytes.Count(current[:i], []byte("\n"))) + " " + next + contextAt(current, i, mask)
			}
		}
		return nil, nil, &faults.Failure{Code: diagcatalog.TextNotFound, Detail: diagcatalog.Text(diagcatalog.EditFailure, path, diagcatalog.Text(diagcatalog.TexteditOldTextDoesNotOccurInThe)), Next: next}
	}
	// Starting one byte later also detects overlapping duplicate matches.
	if next := bytes.Index(current[start+1:], []byte(oldText)); next >= 0 {
		second := start + 1 + next
		firstLine := 1 + bytes.Count(current[:start], []byte("\n"))
		secondLine := firstLine + bytes.Count(current[start:second], []byte("\n"))
		return nil, nil, &faults.Failure{Code: diagcatalog.AmbiguousText, Detail: diagcatalog.Text(diagcatalog.EditFailure, path, diagcatalog.Text(diagcatalog.TexteditOldTextOccursMoreThanOnce, firstLine, secondLine)), Next: diagcatalog.Text(diagcatalog.TexteditIncludeEnoughUnchangedSurroundingSourceToIdentify) + contextAt(current, start, mask) + contextAt(current, second, mask)}
	}
	text := newText

	if strings.Contains(oldText, "\r\n") && strings.Count(oldText, "\r\n") == strings.Count(oldText, "\n") {
		text = strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\n", "\r\n")
	}
	if strings.HasSuffix(oldText, "\n") && start+len(oldText) < len(current) && text != "" && !strings.HasSuffix(text, "\n") {
		if strings.HasSuffix(oldText, "\r\n") {
			text += "\r\n"
		} else {
			text += "\n"
		}
	}

	end := start + len(oldText)
	out := make([]byte, 0, len(current)-len(oldText)+len(text))
	out = append(out, current[:start]...)
	out = append(out, text...)
	out = append(out, current[end:]...)
	after, err := textformat.Preserve(current, out)
	if err != nil {
		return nil, nil, err
	}
	line := 1 + bytes.Count(current[:start], []byte("\n"))
	last := func(value string) int {
		n := line + strings.Count(value, "\n")
		if strings.HasSuffix(value, "\n") {
			n--
		}
		return n
	}
	span := tool.LineChange{OldStartLine: line, OldEndLine: last(oldText), NewStartLine: line, NewEndLine: last(text)}
	if text == "" && (start == 0 || current[start-1] == '\n') && (end == len(current) || current[end-1] == '\n') {
		span.Removed = true
		span.NewStartLine, span.NewEndLine = 0, 0
	}
	return after, []tool.LineChange{span}, nil
}

// Keep a bounded lookaround so a secret spanning either excerpt edge is masked.
func contextAt(source []byte, at int, mask func(string, int, int) (string, error)) string {
	if mask == nil {
		return ""
	}
	start, end := max(0, at-80), min(len(source), at+80)
	for start < at && !utf8.RuneStart(source[start]) {
		start++
	}
	for end < len(source) && !utf8.RuneStart(source[end]) {
		end++
	}
	base := max(0, start-redaction.MaxCredentialBytes)
	window := source[base:min(len(source), end+redaction.MaxCredentialBytes)]
	excerpt, err := mask(string(window), start-base, end-base)
	if err != nil || !utf8.ValidString(excerpt) {
		return ""
	}
	return "\n" + diagcatalog.Text(diagcatalog.EditContext, excerpt)
}
