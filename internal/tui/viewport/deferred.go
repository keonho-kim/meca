// Purpose: Bound synchronous fold preparation and retain inexpensive offscreen height estimates.
// Pattern: Event-loop-owned admission for cold expanded originals.
// Usage: Transcript.Prepare admits small work; visible pending windows request background preparation.
// Related: internal/tui/viewport/layout_request.go, internal/tui/viewport/block_window.go.
package viewport

import (
	"strings"
	"unsafe"

	"github.com/keonho-kim/meca/internal/tui/markdown"
)

const inlineFoldBytes = 16 << 10

type blockRows struct {
	start       int
	rows        []Line
	clippedCopy bool
}

func (r *blockRows) bytes() int {
	bytes := int(unsafe.Sizeof(*r)) + cap(r.rows)*int(unsafe.Sizeof(Line{}))
	previous := ""
	for i, row := range r.rows {
		bytes += len(row.Text) + cap(row.Spans)*int(unsafe.Sizeof(markdown.Span{}))
		for _, span := range row.Spans {
			bytes += len(span.Text)
		}
		if r.clippedCopy {
			bytes += len(row.Copy.Row.Text) + len(row.Copy.Row.Prefix)
			if i == 0 || row.Copy.Source != previous {
				bytes += len(row.Copy.Source)
				previous = row.Copy.Source
			}
		}
	}
	return bytes
}

func (b *Block) key(width int) blockKey {
	return blockKey{b.Text, width, b.ID, b.Markdown, b.Thinking, b.Centered, b.SpaceAfter, b.Changes}
}

func (b *Block) needsMarkdown() bool {
	l := &b.layout
	return l.markdown && l.parsed == nil && l.packed == nil && l.plan == nil
}

func (b *Block) prepareFold(width int, remaining *int) {
	b.deferred = b.Details != "" && b.Text == b.Details
	if b.Markdown && b.layout.ready && len(b.Text) > inlineFoldBytes {
		b.deferred = true
	}
	if !b.deferred {
		b.prepare(width)
		// Folding can expose an older reply whose height is known but whose
		// Markdown rows were evicted. Recover those rows through the same slot.
		b.deferred = b.Markdown && len(b.Text) > inlineFoldBytes
		return
	}
	key := b.key(width)
	if b.layout.ready && b.layout.key == key {
		if !b.layout.pending && b.needsMarkdown() && b.layout.window == nil && len(b.Text) <= *remaining {
			*remaining -= len(b.Text)
			b.layout.ready = false
			b.prepare(width)
		}
		return
	}
	if b.live && b.stream.RetainedBytes() > 0 && b.layout.key.width == width && b.layout.key.text != "" && strings.HasPrefix(b.Text, b.layout.key.text) {
		// Preserve normal incremental streaming. Cold fold transitions release
		// the stream and take the deferred path instead.
		b.prepare(width)
		return
	}
	if len(b.Text) <= *remaining {
		*remaining -= len(b.Text)
		b.prepare(width)
		return
	}
	// Estimates reserve scroll space without parsing or wrapping the original. The event
	// anchor remains a block ID and row while visible measurements settle.
	height := max(1, len(b.Text)/max(1, width))
	if b.layout.ready && b.layout.key.width == width && b.layout.key.text != "" && strings.HasPrefix(b.Text, b.layout.key.text) {
		height = max(height, b.layout.total-b.layout.trim)
	}
	b.stream = markdown.Stream{}
	b.layout = blockLayout{key: key, ready: true, pending: true, total: height}
}

func (b *Block) cachedWindow(start, count int) ([]Line, bool) {
	w := b.layout.window
	if w == nil || start < w.start || start+count > w.start+len(w.rows) {
		return nil, false
	}
	return w.rows[start-w.start : start-w.start+count], true
}

func (b *Block) pendingWindow(out []Line, start, count int) []Line {
	b.layout.pending = true
	b.layout.requestStart, b.layout.requestCount = start, count
	for row := range count {
		if old, ok := b.cachedWindow(start+row, 1); ok {
			out = append(out, old[0])
			continue
		}
		text := ""
		if row == 0 {
			text = "…"
			if b.layout.failure != "" {
				text = b.layout.failure
			}
		}
		out = append(out, Line{ID: b.ID, Row: start + row, Thinking: b.Thinking, Text: text})
	}
	return out
}

func cloneRows(rows []Line) []Line {
	for first := 0; first < len(rows); {
		source := rows[first].Copy.Source
		end := first + 1
		start, limit := rows[first].Copy.Row.Start, rows[first].Copy.Row.End
		for end < len(rows) && rows[end].Copy.Source == source {
			start = min(start, rows[end].Copy.Row.Start)
			limit = max(limit, rows[end].Copy.Row.End)
			end++
		}
		clipped := strings.Clone(source[start:limit])
		for i := first; i < end; i++ {
			rows[i].Copy.Source = clipped
			rows[i].Copy.Row.Start -= start
			rows[i].Copy.Row.End -= start
			rows[i].Copy.Row.Text = strings.Clone(rows[i].Copy.Row.Text)
			rows[i].Copy.Row.Prefix = strings.Clone(rows[i].Copy.Row.Prefix)
		}
		first = end
	}
	for i := range rows {
		rows[i].Text = strings.Clone(rows[i].Text)
		spans := make([]markdown.Span, len(rows[i].Spans))
		for j, span := range rows[i].Spans {
			spans[j] = markdown.Span{Text: strings.Clone(span.Text), Style: span.Style}
		}
		rows[i].Spans = spans
	}
	return rows
}
