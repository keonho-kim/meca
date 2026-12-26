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

func TestFragmentAndLineEditsShareOriginalCoordinates(t *testing.T) {
	before := []byte("첫 줄\r\n녹색 배와 작은 별.\r\n끝")
	diff := "@@ text\n-작은 별\n+새벽달\n@@\n-첫 줄\n+1\n+2\n@@ text\n-녹색\n+푸른\n@@ text\n-끝\n+"
	got, spans, err := Patch(before, diff)
	if err != nil || string(got) != "1\r\n2\r\n푸른 배와 새벽달." || len(spans) != 3 || spans[1].OldStartLine != 2 || spans[1].NewStartLine != 3 || spans[1].NewEndLine != 3 || !spans[2].Removed {
		t.Fatal(string(got), spans, err)
	}
}

func TestMultilineTextHunksMatchWholeLines(t *testing.T) {
	before := []byte("prefix one\r\nold\r\none\r\nold\r\nitem\r\nlast word")
	diff := "@@ text\n-word\n+line\n@@ text\n one\n-old\n+new\n@@ text\n-item\n+first\n+second\n+third"
	want := "prefix one\r\nold\r\none\r\nnew\r\nfirst\r\nsecond\r\nthird\r\nlast line"
	got, spans, err := Patch(before, strings.ReplaceAll(diff, "\n", "\r\n"))
	if err != nil || string(got) != want || len(spans) != 3 || spans[0].OldStartLine != 3 || spans[2].NewStartLine != 8 {
		t.Fatal(string(got), spans, err)
	}
	if got, _, err := Patch(before, "@@ text\n-old\n+new\n+extra"); got != nil || err == nil || faults.FailureOf(err).Code != "ambiguous_text" {
		t.Fatal(string(got), err)
	}
}

func TestInvalidFragmentsNeverApplyAnotherChange(t *testing.T) {
	before := []byte("title\nbanana and plum\n")
	for _, bad := range []struct{ diff, code string }{
		{"@@ text\n-ana\n+X", "ambiguous_text"},
		{"@@ text\n-cherry\n+X", "text_not_found"},
		{"@@ text\n-plum\n+X\n@@ text\n-lum\n+Y", "invalid_argument"},
		{"@@ text\n-banana and plum", "invalid_argument"},
		{"@@ text\n banana and plum", "invalid_argument"},
		{"@@ text\n-\n+X", "invalid_argument"},
		{"@@ text\n+X\n-banana and plum", "invalid_argument"},
		{"@@ text\n title\n+X", "invalid_argument"},
		{"@@ text\n and plum\n+X", "text_not_found"},
		{"@@ text\n-plum\n+X\n+Y", "text_not_found"},
		{"@@\n-plum\n+Y", "text_not_found"},
		{"@@\n-banana and plum\n+pear\n*** End Patch", "invalid_argument"},
	} {
		got, _, err := Patch(before, "@@\n-title\n+new title\n"+bad.diff)
		if err == nil || (faults.Code(err) != bad.code && faults.FailureOf(err).Code != bad.code) || got != nil || string(before) != "title\nbanana and plum\n" {
			t.Fatalf("unsafe edit: %q, %v", got, err)
		}
	}
}
