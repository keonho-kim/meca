// Purpose: Preserve multilingual output when budgeting source bytes and escaped JSON separately.
// Pattern: Boundary comparison with the encoder used by tool results.
// Usage: go test ./internal/textlimit
// Related: internal/textlimit/text.go.
package textlimit

import (
	"encoding/json"
	"testing"
	"unicode/utf8"
)

func TestExcerptBudgets(t *testing.T) {
	const text = "a한🙂\n<&>\u2028\""
	body := []byte(text)
	encoded, _ := json.Marshal(text)
	for limit := 0; limit <= len(encoded); limit++ {
		prefix, suffix := Prefix(text, limit), Suffix(body, limit)
		if !utf8.ValidString(prefix) || !utf8.Valid(suffix) || len(prefix) > limit || len(suffix) > limit {
			t.Fatal("partial character or excess bytes at", limit)
		}
		end := JSONPrefixLen(body, limit)
		quote, _ := json.Marshal(text[:end])
		if !utf8.ValidString(text[:end]) || len(quote)-2 > limit {
			t.Fatal("escaped prefix exceeds budget", limit)
		}
		if end < len(text) {
			_, n := utf8.DecodeRuneInString(text[end:])
			longer, _ := json.Marshal(text[:end+n])
			if len(longer)-2 <= limit {
				t.Fatal("one more character fits", limit)
			}
		}
	}
}
