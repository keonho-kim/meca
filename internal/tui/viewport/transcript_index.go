// Purpose: Preserve unchanged history layout and rebuild updated blocks and the live suffix.
// Pattern: Event-loop-owned incremental prefix projection.
// Usage: Transcript.Prepare reads View mutations and resets on reflow, prepend, trimming or detail changes.
// Related: internal/tui/viewport/window.go, internal/tui/viewport/viewport.go, internal/tui/viewport/details.go.
package viewport

// Prepare consumes history owned by View; callers change its blocks through
// AppendBlock, Update, Prepend and ToggleDetails so unchanged prefixes remain reusable.
func (t *Transcript) Prepare(width int, view *View, live []*Block) {
	t.releasePrepared()
	t.view = view
	t.live = live
	t.activeStreams(view)

	history := view.Blocks
	var head *Block
	if len(history) > 0 {
		head = &history[0]
	}
	reset := t.width != width || t.historyHead != head || t.historyRevision != view.layoutRevision || len(history) < t.historyLength
	if reset || view.dirtyID != 0 {
		t.tail = nil
	}
	t.pendingCommands(view, live)
	if !reset {
		t.updateSuffix(view)
	}
	view.dirtyID = 0
	changed := reset || len(history) != t.historyLength
	if reset {
		for _, block := range t.visible {
			block.visible = false
		}
		clear(t.visible)
		t.visible = t.visible[:0]
		for i := range history {
			history[i].visible = false
		}
		clear(t.sections)
		t.sections = t.sections[:0]
		t.historyLength, t.historySections, t.historyRows, t.historyTrailing = 0, 0, 0, 0
	}
	previous := t.sections
	t.sections = t.sections[:t.historySections]
	t.width, t.total = width, t.historyRows
	trailing := t.historyTrailing
	remaining := inlineFoldBytes
	push := func(part section) {
		part.start = t.total
		i := len(t.sections)
		if i >= len(previous) || previous[i] != part {
			changed = true
		}
		t.sections = append(t.sections, part)
		t.total += part.count
	}
	add := func(block *Block) {
		part := section{block: block}
		block.prepareFold(width, &remaining)
		count := block.layout.total - block.layout.trim
		if count == 0 {
			return
		}
		skip := max(0, block.layout.leading-max(0, maxBoundaryBlanks-trailing))
		part.key, part.skip, part.count = block.layout.key, skip, count-skip
		push(part)
		trailing = min(maxBoundaryBlanks, block.layout.trailing)
	}
	if reset || t.historyLength < len(history) {
		t.batch.joined = false
	}
	for i := t.historyLength; i < len(history); i++ {
		if view.grouped() && len(history[i].Commands) > 0 {
			summary, end := t.commandBlock(view, i)
			add(summary)
			if view.HasOpenTools() {
				for j := i; j <= end; j++ {
					if !history[j].KeepWithNext && view.ToolExpanded(history[j].ID) {
						add(&history[j])
					}
				}
			}
			i = end
			continue
		}
		history[i].live = history[i].Streaming
		add(&history[i])
		if !history[i].visible && !history[i].live {
			t.retainPrepared(&history[i])
		}
	}
	if t.tail != nil && t.tail.last != len(history)-1 {
		t.tail = nil
	}
	t.historyHead, t.historyRevision, t.historyLength = head, view.layoutRevision, len(history)
	t.historySections, t.historyRows, t.historyTrailing = len(t.sections), t.total, trailing
	for _, block := range live {
		if t.batch.joined && block == t.batch.pending {
			continue
		}
		block.live = true
		if block.Reasoning && block.Details != "" {
			view.showDetails(block)
		}
		add(block)
	}
	if len(previous) != len(t.sections) {
		changed = true
	}
	if len(previous) > len(t.sections) {
		clear(previous[len(t.sections):])
	}
	if changed {
		t.rows = nil
	}
	t.enforceCacheBudget()
}
