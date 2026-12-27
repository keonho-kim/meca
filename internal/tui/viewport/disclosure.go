// Purpose: Scope tool disclosure to the clicked row or the current terminal window.
// Pattern: Event-loop selection over stable block IDs, independent of original bodies.
// Usage: Take one snapshot before changing layout. Offscreen calls remain folded.
// Related: internal/tui/session/tool_folding.go, internal/tui/viewport/details.go.
package viewport

import "sort"

func (v *View) ToolExpanded(id int) bool {
	if v.opened == nil {
		return !v.Collapsed
	}
	return v.opened[id]
}

func (v *View) LiveExpanded() bool {
	if v.opened == nil {
		return !v.Collapsed
	}
	return v.liveOpen
}

func (v *View) HasOpenTools() bool { return !v.Collapsed || len(v.opened) > 0 || v.liveOpen }

func (v *View) grouped() bool { return v.Collapsed || v.opened != nil }

// ToolAt distinguishes a disclosure click from starting a selection in a message.
func (t *Transcript) ToolAt(id int, live *Block) bool {
	for _, b := range t.visible {
		if b.ID == id && !b.Reasoning && (b == live || len(b.Commands) != 0 || b.Summary != "") {
			return true
		}
	}
	return false
}

// A click selects one run; a shortcut freezes the visible set before any
// disclosure can displace a neighboring row. The transient block has no
// durable ID and must not lend its state to a future unrelated command.
func (t *Transcript) ToggleWindow(tools *Block, selected *int) (changed, opening bool) {
	v := t.view
	ranges := make([][2]int, 0, len(t.visible))
	live := false
	last := -1
	for _, b := range t.visible {
		if selected != nil && *selected != b.ID {
			continue
		}
		if b == tools {
			live = b.Text != ""
			continue
		}
		if b.live || b.Reasoning || len(b.Commands) == 0 && b.Details == "" && b.DetailRef == nil && b.Summary == "" {
			continue
		}
		blocks := v.Blocks
		i := sort.Search(len(blocks), func(i int) bool { return blocks[i].ID >= b.ID })
		if i >= len(blocks) || blocks[i].ID != b.ID || i <= last {
			continue
		}
		start := i
		if len(blocks[i].Commands) > 0 {
			start = runStart(blocks, i)
			for next := start; next >= 0; next = nextCommand(blocks, next) {
				i = next
			}
			if i == len(blocks)-1 && t.batch.joined {
				live = true
			}
		}
		ranges = append(ranges, [2]int{start, i})
		last = i
		if !v.ToolExpanded(blocks[start].ID) {
			opening = true
		}
	}
	if selected != nil && len(ranges) == 0 && !live {
		return false, false
	}
	if live && !v.LiveExpanded() {
		opening = true
	}
	if selected == nil {
		opening = v.Collapsed
		v.ToggleDetails(ranges...)
	} else {
		if live {
			v.liveOpen = opening
		}
		v.setRanges(ranges, opening)
	}
	return true, opening
}

func (v *View) setRanges(ranges [][2]int, opening bool) {
	v.ensureBytes()
	if v.opened == nil {
		v.opened = make(map[int]bool)
	}
	for _, r := range ranges {
		for i := r[0]; i <= r[1]; i++ {
			b := &v.Blocks[i]
			if b.KeepWithNext || b.Reasoning || b.Details == "" && b.DetailRef == nil && b.Summary == "" && len(b.Commands) == 0 {
				continue
			}
			before := b.bytes()
			if opening {
				v.opened[b.ID] = true
			} else {
				delete(v.opened, b.ID)
			}
			v.showDetails(b)
			v.sourceBytes += b.bytes() - before
			if b.ID == v.AnchorID {
				v.AnchorRow = 0
				if len(b.Commands) > 0 && !opening {
					v.AnchorID = v.Blocks[runStart(v.Blocks, i)].ID
				}
			}
		}
	}

	v.layoutRevision++
}

func (v *View) EndLiveTools() {
	if v.opened != nil {
		v.liveOpen = !v.Collapsed
	}
}

func sameRun(a, b Block) bool {
	if len(a.Commands) == 0 || len(b.Commands) == 0 {
		return false
	}
	x, y := a.Commands[0], b.Commands[0]
	return x.Agent == y.Agent && x.Run == y.Run
}

func nextCommand(blocks []Block, i int) int {
	j := i + 1
	if j < len(blocks) && blocks[j].KeepWithNext {
		j++
	}
	if j < len(blocks) && sameRun(blocks[i], blocks[j]) {
		return j
	}
	return -1
}

func runStart(blocks []Block, i int) int {
	for i > 0 {
		j := i - 1
		if blocks[j].KeepWithNext {
			j--
		}
		if j < 0 || !sameRun(blocks[j], blocks[i]) {
			break
		}
		i = j
	}
	return i
}
