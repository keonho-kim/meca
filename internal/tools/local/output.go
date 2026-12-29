// Purpose: Select UTF-8-safe head and tail excerpts from sanitized command output.
// Pattern: Pure bounded display projection.
// Usage: Live and final command projections share the same excerpt selection.
// Related: internal/tools/local/command.go, internal/tools/local/executor.go.
package local

import "github.com/keonho-kim/meca/internal/textlimit"

// Live polling keeps a small rolling window. A settled command can use
// the decision's allowance. Bound both search and shell projections so
// worst-case JSON expansion still fits the native reply channel.
const outputExcerptBytes = 32 * 1024
const maxProjectedText = 1 << 20

func commandExcerpt(text string, limit int) string {
	if len(text) <= limit {
		return text
	}
	return textlimit.Prefix(text, limit/2) + "\n[output excerpt; inspect the captured log path for omitted text]\n" + textlimit.Suffix(text, limit/2)
}
