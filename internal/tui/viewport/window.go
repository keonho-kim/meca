// Purpose: Compose sparse block layouts into a scrollable transcript without retaining all wrapped rows.
// Pattern: Indexed presentation projection.
// Usage: Session owns Transcript and requests only the visible window for rendering and copying.
// Related: internal/tui/viewport/transcript_index.go, internal/tui/viewport/block_layout.go, internal/tui/session/chat_projection.go.
package viewport

import "sort"

type section struct {
	block              *Block
	key                blockKey
	start, skip, count int
}
type Transcript struct {
	tail                        *commandTail
	batch                       commandBatch
	view                        *View
	active                      []*Block
	historyHead                 *Block
	historyRevision             uint64
	historyLength               int
	historySections             int
	historyRows                 int
	historyTrailing             int
	visible, spareVisible       []*Block
	prepared                    []*Block
	preparedHead, preparedBytes int
	live                        []*Block
	sections                    []section
	width, total                int
	rows                        []Line
	windowStart, windowCount    int
}

func (t *Transcript) Count() int { return t.total }
func (t *Transcript) Window(start, count int) []Line {
	start = max(0, start)
	count = min(count, max(0, t.total-start))
	if t.rows != nil && t.windowStart == start && t.windowCount == count {
		return t.rows
	}
	previous := t.visible
	t.visible, t.spareVisible = t.spareVisible[:0], nil
	for _, block := range previous {
		block.visible = false
	}
	defer func() {
		for _, block := range previous {
			if !block.visible && !block.live {
				block.releaseParsed()
			}
		}
		clear(previous)
		t.spareVisible = previous[:0]
		t.releasePrepared()
		t.enforceCacheBudget()
	}()
	if count < 1 || start >= t.total {
		t.rows = nil
		return nil
	}
	count = min(count, t.total-start)
	at := t.sectionAt(start)
	remaining := inlineFoldBytes
	rows := make([]Line, 0, count)
	for ; at < len(t.sections) && len(rows) < count; at++ {
		part := t.sections[at]
		part.block.visible = true
		t.visible = append(t.visible, part.block)
		offset := max(0, start-part.start)
		first := len(rows)
		b := part.block
		// Recover a small known layout synchronously when it re-enters
		// the viewport. The allowance is shared by the whole frame.
		if b.deferred && !b.layout.pending && b.needsMarkdown() && b.layout.window == nil && len(b.Text) <= remaining {
			remaining -= len(b.Text)
			b.layout.ready = false
			b.prepare(t.width)
		}
		rows = part.block.appendWindow(rows, t.width, part.skip+offset, min(count-len(rows), part.count-offset))
		// Attach roles only to visible rows, independently of wrapping and cached text.
		for i := first; i < len(rows); i++ {
			switch {
			case b.RequestEnd > 0 && rows[i].Copy.Row.Start < b.RequestEnd:
				rows[i].Role = RequestLine
			case b.RequestEnd > 0 || b.KeepWithNext:
				rows[i].Role = SpeakerLine
			case b.Centered:
				rows[i].Role = SummaryLine
			case len(b.Commands) > 0 && (b.Thinking || b.live):
				rows[i].Role = CommandLine
			}
		}
		if part.block.layout.pending && part.block.layout.failure == "" && t.view.Loading != "" && len(rows) > first && rows[first].Text == "…" && rows[first].Copy.Source == "" {
			rows[first].Text = t.view.Loading
		}
	}
	t.rows, t.windowStart, t.windowCount = rows, start, count
	return rows
}
func (t *Transcript) sectionAt(row int) int {
	return sort.Search(len(t.sections), func(i int) bool { return t.sections[i].start+t.sections[i].count > row })
}

func (t *Transcript) Start(v *View, height int) int {
	last := max(0, t.total-max(1, height))
	if v.Follow {
		return last
	}
	at := sort.Search(len(t.sections), func(i int) bool { return t.sections[i].block.ID >= v.AnchorID })
	for _, part := range t.sections[at:] {
		if part.block.ID > v.AnchorID {
			return min(part.start, last)
		}
		if part.block.ID == v.AnchorID {
			local := v.AnchorRow - part.block.layout.trim - part.skip
			if local < part.count {
				return min(part.start+max(0, local), last)
			}
		}
	}
	return last
}
func (t *Transcript) Seek(v *View, index, height int) {
	last := max(0, t.total-max(1, height))
	index = max(0, min(last, index))
	v.Follow = index == last
	// Seeking is index arithmetic. Rendering a one-line window here would
	// evict the rest of the current frame on every wheel tick.
	i := t.sectionAt(index)
	if i < len(t.sections) {
		part := &t.sections[i]
		v.AnchorID = part.block.ID
		v.AnchorRow = part.block.layout.trim + part.skip + index - part.start
	}
}
func (t *Transcript) Scroll(v *View, n, height int) { t.Seek(v, t.Start(v, height)+n, height) }

// VisibleStart resolves short, previously offscreen blocks before the first
// paint at a new scroll position. Batch all height changes into one reflow.
// Large originals continue through the single background layout worker.
func (t *Transcript) VisibleStart(height int) int {
	start := t.Start(t.view, height)
	if height <= 0 || t.rows != nil && start == t.windowStart && height == t.windowCount {
		return start
	}
	remaining := inlineFoldBytes
	// Include the adjacent block at either edge: measuring the first
	// or last estimated row can expose its neighbor in the same frame.
	first, last := t.sectionAt(start), t.sectionAt(start+height-1)
	for i := max(0, first-1); i < min(len(t.sections), last+2); i++ {
		b := t.sections[i].block
		if b.live || !b.layout.pending || b.layout.failure != "" || len(b.Text) > remaining {
			continue
		}
		remaining -= len(b.Text)
		b.layout.ready = false
		b.prepare(t.width)
		t.layoutChanged(b.ID)
	}
	if remaining != inlineFoldBytes {
		t.Prepare(t.width, t.view, t.live)
		start = t.Start(t.view, height)
	}
	return start
}
