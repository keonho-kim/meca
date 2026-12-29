// Purpose: Update one stable live history block while preserving its incremental Markdown state.
// Pattern: Event-loop-owned mutation with suffix invalidation.
// Usage: IRC streams and command cards replace their own block by ID.
// Related: internal/tui/viewport/transcript_index.go, internal/tui/session/team_events.go.
package viewport

import (
	"slices"
	"sort"
)

func (v *View) position(id int) int {
	return sort.Search(len(v.Blocks), func(i int) bool { return v.Blocks[i].ID >= id })
}

func (v *View) blockByID(id int) *Block {
	i := v.position(id)
	if i == len(v.Blocks) || v.Blocks[i].ID != id {
		return nil
	}
	return &v.Blocks[i]
}

// Adjacent checks that both members of a live header/body pair survived trimming.
func (v *View) Adjacent(header, body int) bool {
	if header == 0 || body == 0 {
		return false
	}
	i := v.position(header)
	return i+1 < len(v.Blocks) && v.Blocks[i].ID == header && v.Blocks[i+1].ID == body
}

func (v *View) Update(id int, value Block) bool {
	block := v.blockByID(id)
	if block == nil {
		return false
	}
	v.replaceBlock(block, value)
	return true
}

// Revise applies a presentation-only edit by stable identity in a single lookup.
// The callback edits a value copy and must not mutate the view or shared slices.
func (v *View) Revise(id int, edit func(*Block)) bool {
	block := v.blockByID(id)
	if block == nil {
		return false
	}
	value := *block
	edit(&value)
	v.replaceBlock(block, value)
	return true
}

func (v *View) replaceBlock(block *Block, value Block) {
	v.ensureBytes()
	id := block.ID
	// Normalize incoming details before comparison without disturbing the
	// owned block's prepared layout when the visible value is unchanged.
	value.ID = id
	v.showDetails(&value)
	if block.samePresentation(&value) {
		return
	}
	wasStreaming := block.Streaming
	block.foldLayout = nil
	v.sourceBytes -= block.bytes()
	block.Text, block.Summary, block.Details = value.Text, value.Summary, value.Details
	block.Changes, block.Markdown, block.Thinking, block.Centered = value.Changes, value.Markdown, value.Thinking, value.Centered
	block.Commands = value.Commands
	block.Streaming = value.Streaming
	block.Reasoning = value.Reasoning
	block.KeepWithNext = value.KeepWithNext
	block.RequestEnd = value.RequestEnd
	block.SpaceAfter = value.SpaceAfter
	block.DetailRef = value.DetailRef
	block.DetailPage, block.DetailPages = value.DetailPage, value.DetailPages
	if wasStreaming && !value.Streaming {
		block.finishStream()
	}
	v.sourceBytes += block.bytes()
	v.trackStream(id, value.Streaming)
	if v.dirtyID == 0 || id < v.dirtyID {
		v.dirtyID = id
	}
	v.bound(false)
}

func (b *Block) samePresentation(value *Block) bool {
	return slices.Equal(b.Commands, value.Commands) && b.Text == value.Text && b.Summary == value.Summary && b.Details == value.Details &&
		b.Changes == value.Changes && b.DetailRef == value.DetailRef &&
		b.DetailPage == value.DetailPage && b.DetailPages == value.DetailPages &&
		b.Markdown == value.Markdown && b.Thinking == value.Thinking && b.Centered == value.Centered &&
		b.RequestEnd == value.RequestEnd && b.Streaming == value.Streaming && b.Reasoning == value.Reasoning && b.KeepWithNext == value.KeepWithNext && b.SpaceAfter == value.SpaceAfter
}

func (t *Transcript) updateSuffix(view *View) {
	if view.dirtyID == 0 {
		if !view.grouped() || t.historyLength == 0 || t.historyLength == len(view.Blocks) || len(view.Blocks[t.historyLength-1].Commands) == 0 {
			return
		}
		view.dirtyID = view.Blocks[t.historyLength-1].ID
	}
	index := view.position(view.dirtyID)
	if view.grouped() && index <= t.historyLength && index < len(view.Blocks) {
		if t.tail != nil && t.tail.start <= index {
			index = t.tail.start
		} else {
			index = commandStart(view.Blocks, index)
		}
		view.dirtyID = view.Blocks[index].ID
	}
	if index >= t.historyLength {
		return
	}
	section := sort.Search(t.historySections, func(i int) bool { return t.sections[i].block.ID >= view.dirtyID })
	t.historyLength, t.historySections = index, section
	t.historyRows, t.historyTrailing = 0, 0
	if section > 0 {
		previous := t.sections[section-1]
		t.historyRows = previous.start + previous.count
		t.historyTrailing = min(maxBoundaryBlanks, previous.block.layout.trailing)
	}
	t.rows = nil
}
