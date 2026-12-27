// Purpose: Draw bounded grapheme clusters using their actual terminal cell widths.
// Pattern: Presentation primitive.
// Usage: Used by session and startup renderers for Unicode-safe text.
// Related: internal/tui/view/input.go, internal/tui/view/header.go, internal/tui/startup/resume.go.
package view

import (
	"github.com/gdamore/tcell/v3"
	"github.com/rivo/uniseg"
)

// Text returns the number of cells drawn so callers can clear only unused padding.
func Text(screen tcell.Screen, x, y, width int, value string, style tcell.Style) int {
	start, end := x, x+width
	for len(value) > 0 && x < end {
		// A following non-ASCII rune may extend the last printable byte into
		// a combining sequence. Leave that byte for the grapheme iterator.
		n := 0
		for n < len(value) && n < end-x && value[n] >= ' ' && value[n] <= '~' && (n+1 == len(value) || value[n+1] < 0x80) {
			n++
		}
		if n > 0 {
			screen.PutStrStyled(x, y, value[:n], style)
			x += n
			value = value[n:]
			continue
		}
		cluster, rest, cells, _ := uniseg.FirstGraphemeClusterInString(value, -1)
		if x+cells > end {
			break
		}
		screen.Put(x, y, cluster, style)
		x += cells
		value = rest
	}
	return x - start
}
