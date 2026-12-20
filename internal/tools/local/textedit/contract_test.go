// Purpose: Verify source matching, reported lines and newline preservation.
// Pattern: Feature-level behavior tests.
// Usage: go test ./internal/tools/local/textedit.
// Related: internal/tools/local/textedit/edit.go, internal/tools/local/candidate.go.
package textedit

import (
	"strings"
	"testing"

	faults "github.com/keonho-kim/meca/internal/diagnostics/fault"
)

func TestAmbiguousAndMissingSourceReturnSpecificFailures(t *testing.T) {
	for _, tc := range []struct{ source, old, code string }{
		{"aaaa", "aa", "ambiguous_text"},
		{"a\nrepeat\nb\nrepeat", "repeat", "ambiguous_text"},
		{"current", "previous", "text_not_found"},
		{"one\ntwo\nthree", "two\nfour", "text_not_found"},
	} {
		after, _, err := Replace("/source", []byte(tc.source), tc.old, "new", func(text string, start, end int) (string, error) {
			return strings.ReplaceAll(text[start:end], "repeat", "[masked]"), nil
		})
		if err == nil || faults.FailureOf(err).Code != tc.code || after != nil {
			t.Fatalf("%+v: result=%q err=%v", tc, after, err)
		}
		if tc.old == "two\nfour" && !strings.Contains(faults.FailureOf(err).Next, "line 2") {
			t.Fatal(err)
		}
		if tc.old == "repeat" && (!strings.Contains(err.Error(), "lines 2 and 4") || !strings.Contains(faults.FailureOf(err).Next, "[masked]") || strings.Contains(faults.FailureOf(err).Next, "repeat")) {
			t.Fatal(err)
		}
	}
}

func TestCRLFAndFinalNewlineRemainPreserved(t *testing.T) {
	after, spans, err := Replace("/source", []byte("a\r\nb\r\n"), "b\r\n", "B\nC", nil)
	if err != nil || len(spans) != 1 || spans[0].OldStartLine != 2 || spans[0].NewEndLine != 3 || string(after) != "a\r\nB\r\nC\r\n" {
		t.Fatalf("result=%q err=%v", after, err)
	}
	after, _, err = Replace("/source", []byte("abc"), "b", "", nil)
	if err != nil || string(after) != "ac" {
		t.Fatalf("result=%q err=%v", after, err)
	}
}
