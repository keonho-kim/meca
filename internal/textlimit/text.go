// Purpose: Cut valid UTF-8 at complete scalar boundaries for plain and JSON byte budgets.
// Pattern: Allocation-free byte slices shared by storage, model and display projections.
// Usage: The caller owns the budget, omission marker and whether a small view needs copying.
// Related: internal/agent/recall/window.go, internal/commands/server/projection.go.
package textlimit

import "unicode/utf8"

// Prefix and Suffix return views. Callers holding a small part of a large buffer
// beyond its lifetime should detach the view at the ownership boundary.
func Prefix[T ~string | ~[]byte](value T, limit int) T {
	if len(value) <= limit {
		return value
	}
	limit = max(0, limit)
	for limit > 0 && !utf8.RuneStart(value[limit]) {
		limit--
	}
	return value[:limit]
}

func Suffix[T ~string | ~[]byte](value T, limit int) T {
	if len(value) <= limit {
		return value
	}
	start := len(value) - max(0, limit)
	for start < len(value) && !utf8.RuneStart(value[start]) {
		start++
	}
	return value[start:]
}

// JSONPrefixLen counts the encoded size including encoding/json HTML escapes.
// Quotes around the excerpt are already included in its empty JSON envelope.
func JSONPrefixLen(body []byte, budget int) int {
	end := 0
	for end < len(body) {
		r, width := utf8.DecodeRune(body[end:])
		encoded := width
		switch r {
		case '"', '\\', '\b', '\f', '\n', '\r', '\t':
			encoded = 2
		case '<', '>', '&', '\u2028', '\u2029':
			encoded = 6
		default:
			if r < 0x20 {
				encoded = 6
			}
		}
		if encoded > budget {
			break
		}
		budget -= encoded
		end += width
	}
	return end
}
