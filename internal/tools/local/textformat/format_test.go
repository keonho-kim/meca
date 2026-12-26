// Purpose: Verify source formatting and redaction at newline boundaries.
// Pattern: Feature-level behavior tests.
// Usage: go test ./internal/tools/local/textformat.
// Related: internal/tools/local/textformat/format.go, internal/tools/local/textformat/source.go, internal/tools/local/command.go.
package textformat

import (
	"strings"
	"testing"

	"github.com/keonho-kim/meca/internal/config/credentials"
)

func TestPreserve(t *testing.T) {
	for _, tc := range []struct {
		before, after, want string
		fail                bool
	}{
		{"old\n", "new", "new\n", false},
		{"old\r\n", "new", "new\r\n", false},
		{"old", "new", "new", false},
		{"old", "new\n", "", true},
		{"old\n", "new\n\n", "new\n\n", false},
		{"old\n", "", "", false},
		{"", "new", "new", false},
		{"old\r\n", "new\n", "", true},
		{"one\r\ntwo\n", "new\n", "", true},
		{"one\ntwo\r\n", "new\r\n", "", true},
		{"one\rtwo\n", "new\n", "new\n", false},
		{"one\rtwo", "new", "new", false},
	} {
		got, err := Preserve([]byte(tc.before), []byte(tc.after))
		if (err != nil) != tc.fail || !tc.fail && string(got) != tc.want {
			t.Fatalf("%q -> %q: %q %v", tc.before, tc.after, got, err)
		}
	}
}

func TestSourceRedactionPreservesOnlyUnmaskedCRLF(t *testing.T) {
	v := &credentials.Vault{}
	v.Remember("private-key")
	if got := RedactSource("a\r\nb\r\n", v.Redact); got != "a\r\nb\r\n" {
		t.Fatalf("CRLF source changed: %q", got)
	}
	if got := RedactSource("private-key\r\n", v.Redact); strings.Contains(got, "private-key") {
		t.Fatal("secret exposed")
	}
	if got := RedactSource("a\x1bb\r\n", v.Redact); strings.ContainsRune(got, '\x1b') {
		t.Fatal("terminal control exposed")
	}
}
