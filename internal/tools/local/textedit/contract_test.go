// Purpose: Verify source matching, reported lines and newline preservation.
// Pattern: Feature-level behavior tests.
// Usage: go test ./internal/tools/local/textedit.
// Related: internal/tools/local/textedit/patch.go, internal/tools/local/candidate.go.
package textedit

import (
	"strings"
	"testing"

	faults "github.com/keonho-kim/meca/internal/diagnostics/fault"
)

func TestAmbiguousAndMissingSourceReturnSpecificFailures(t *testing.T) {
	for _, tc := range []struct{ source, old, code string }{
		{"a\na\na", "a\na", "ambiguous_text"},
		{"a\nrepeat\nb\nrepeat", "repeat", "ambiguous_text"},
		{"current", "previous", "text_not_found"},
		{"one\ntwo\nthree", "two\nfour", "text_not_found"},
	} {
		after, _, err := Patch([]byte(tc.source), "@@\n-"+strings.ReplaceAll(tc.old, "\n", "\n-")+"\n+new")
		if err == nil || faults.FailureOf(err).Code != tc.code || after != nil {
			t.Fatalf("%+v: result=%q err=%v", tc, after, err)
		}
	}
}

func TestCRLFAndFinalNewlineRemainPreserved(t *testing.T) {
	after, spans, err := Patch([]byte("a\r\nb\r\n"), "@@\n-b\n+B\n+C")
	if err != nil || len(spans) != 1 || spans[0].OldStartLine != 2 || spans[0].NewEndLine != 3 || string(after) != "a\r\nB\r\nC\r\n" {
		t.Fatalf("result=%q err=%v", after, err)
	}
	after, _, err = Patch([]byte("abc"), "@@\n-abc\n+ac")
	if err != nil || string(after) != "ac" {
		t.Fatalf("result=%q err=%v", after, err)
	}
}

func TestAppendLines(t *testing.T) {
	for _, tc := range []struct{ before, diff, want string }{
		{"", "@@ EOF\n+first", "first\n"},
		{"start", "@@ EOF\n+next\n+\n", "start\nnext\n\n"},
		{"start\r\n", "@@ EOF\r\n+end", "start\r\nend\r\n"},
	} {
		out, _, err := Patch([]byte(tc.before), tc.diff)
		if err != nil || string(out) != tc.want {
			t.Fatalf("%q: %q %v", tc.diff, out, err)
		}
	}
	if _, _, err := Patch([]byte("start"), "@@ EOF\n+good\n-bad"); err == nil {
		t.Fatal("accepted a deletion at EOF")
	}
}

func TestDisjointHunksUseOriginalPositions(t *testing.T) {
	before := []byte("one\ntwo\nthree\n")
	after, spans, err := Patch(before, "@@\n-three\n+THREE\n@@\n-wo\n+wo\n@@\n-one\n+row\n+ONE")
	if err != nil || string(after) != "row\nONE\ntwo\nTHREE\n" || len(spans) != 2 || spans[0].OldStartLine != 1 || spans[1].OldStartLine != 3 || spans[1].NewStartLine != 4 {
		t.Fatal(string(after), spans, err)
	}
	if got, _, err := Patch(before, "@@\n-two\n+2\n@@\n-one\n-two\n+both"); err == nil || got != nil {
		t.Fatal("overlap applied")
	}
	if got, changes, err := Patch(before, "@@\n-two\n+two"); err != nil || len(changes) != 0 || string(got) != string(before) {
		t.Fatal("unchanged edit", err)
	}
}
