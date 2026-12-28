// Purpose: Share repeated portions of string values while preserving each exact middle.
// Pattern: Lossless text projection before a possible RTK filter.
// Usage: Rows calls compactText for string columns and filters the largest remainder.
// Related: internal/tools/rtk/columns.go, internal/tools/rtk/summary.go.
package rtk

import (
	"bytes"
	"context"
	"encoding/json"
	"encoding/json/jsontext"
	"strings"
	"unicode/utf8"
)

// Only nonempty single-line strings can be joined without ambiguity.
func (c *column) compactText() string {
	d := jsontext.NewDecoder(bytes.NewBuffer(c.data))
	if _, err := d.ReadToken(); err != nil {
		return ""
	}
	var lines strings.Builder
	lines.Grow(len(c.data))
	var first string
	var left, right, shortest int
	for d.PeekKind() != ']' {
		t, err := d.ReadToken()
		if err != nil {
			return ""
		}
		s := t.String()
		if s == "" || strings.ContainsAny(s, "\r\n\x00") {
			return ""
		}
		if first == "" {
			first = s
			left, right, shortest = len(s), len(s), len(s)
		} else {
			shortest = min(shortest, len(s))
			i := 0
			for i < min(left, len(s)) && s[i] == first[i] {
				i++
			}
			left = i
			i = 0
			for i < min(right, len(s)) && s[len(s)-1-i] == first[len(first)-1-i] {
				i++
			}
			right = i
			lines.WriteByte('\n')
		}
		lines.WriteString(s)
	}
	// Keep UTF-8 characters and decimal identifiers together.
	for left > 0 && (left < len(first) && !utf8.RuneStart(first[left]) || digit(first[left-1])) {
		left--
	}
	right = min(right, shortest-left)
	for right > 0 && (!utf8.RuneStart(first[len(first)-right]) || digit(first[len(first)-right])) {
		right--
	}
	text := lines.String()
	if left+right == 0 {
		return text
	}
	if seq := Sequence(text); seq != "" {
		c.data = []byte(`{"sequence":` + seq + "}")
		return ""
	}
	values := []byte{'['}
	for s := range strings.SplitSeq(text, "\n") {
		if len(values) > 1 {
			values = append(values, ',')
		}
		values, _ = jsontext.AppendQuote(values, s[left:len(s)-right])
	}
	view, err := json.Marshal(struct {
		Prefix string          `json:"prefix,omitempty"`
		Values json.RawMessage `json:"values"`
		Suffix string          `json:"suffix,omitempty"`
	}{first[:left], append(values, ']'), first[len(first)-right:]})
	if err == nil && len(view) < len(c.data)*3/4 {
		c.data = view
		if len(view) < MinBytes {
			return ""
		}
	}
	return text
}

// Compare against the best lossless representation. A shortened preview
// is deliberately distinct from a column of complete positional values.
func (c *column) filter(ctx context.Context, lines string) bool {
	if v := Text(ctx, lines, ""); len(v.Body) > 0 && len(v.Body) < len(c.data)*3/4 {
		c.data = v.Body
		return v.Truncated
	}
	return false
}
