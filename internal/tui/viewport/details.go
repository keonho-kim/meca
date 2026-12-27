// Purpose: Fold reasoning and tool results independently while preserving their originals.
// Pattern: Presentation state transition.
// Usage: History projection and Ctrl+O/Ctrl+G apply the corresponding display preference.
// Related: internal/tui/viewport/viewport.go, internal/tui/transcript/events.go.
package viewport

import (
	"sort"

	runrecord "github.com/keonho-kim/meca/internal/agent/record"
	"github.com/keonho-kim/meca/internal/tui/markdown"
)

func (v *View) showDetails(block *Block) {
	if block.Reasoning {
		text := block.Details
		if v.AutoCollapseThinking {
			text = block.Summary
		}
		block.showFolded(text)
		return
	}
	if block.DetailRef != nil && !v.ToolExpanded(block.ID) {
		block.releaseDetails()
	}
	if block.Details != "" {
		text := block.Details
		if !v.ToolExpanded(block.ID) {
			text = block.Summary
		}
		block.showFolded(text)
	}
}

func (b *Block) releaseDetails() {
	b.Details, b.Text = "", b.Summary
	b.Changes = nil
	b.layout = blockLayout{}
	b.foldLayout = nil
	b.deferred = false
	b.stream = markdown.Stream{}
}

// Keep reloadable summaries before dropping whole history blocks. Visible
// details and the newest result keep their normal expanded presentation.
func (v *View) releaseColdDetails() {
	for i := 0; i < len(v.Blocks)-1 && v.sourceBytes > sourceMemoryBudget; i++ {
		block := &v.Blocks[i]
		if block.visible || block.Streaming || block.DetailRef == nil || block.Details == "" {
			continue
		}
		before := block.bytes()
		block.releaseDetails()
		v.sourceBytes += block.bytes() - before
		v.layoutRevision++
	}
}

func (v *View) HasDetails() bool {
	for _, block := range v.Blocks {
		if !block.Reasoning && (block.Details != "" || block.DetailRef != nil) {
			return true
		}
	}
	return false
}

// ToggleDetails sets the default for subsequent calls. Interactive views pass
// the visible ranges, including an empty slice when only live output is visible.
func (v *View) ToggleDetails(ranges ...[2]int) {
	v.Collapsed = !v.Collapsed
	v.liveOpen = !v.Collapsed
	if ranges == nil {
		ranges = [][2]int{{0, len(v.Blocks) - 1}}
	}
	v.setRanges(ranges, !v.Collapsed)
}

// SetThinkingCollapsed updates completed reasoning without changing tool presentation.
func (v *View) SetThinkingCollapsed(collapsed bool) {
	if v.AutoCollapseThinking == collapsed {
		return
	}
	v.AutoCollapseThinking = collapsed
	v.layoutRevision++
	for i := range v.Blocks {
		block := &v.Blocks[i]
		if !block.Reasoning {
			continue
		}
		v.showDetails(block)
		if block.ID == v.AnchorID {
			v.AnchorRow = 0
		}
	}
}

// PendingDetail returns the first visible original that expanded presentation needs.
func (t *Transcript) PendingDetail() (int, *runrecord.EventReference) {
	for _, block := range t.visible {
		if block.DetailRef != nil && block.Details == "" && t.view.ToolExpanded(block.ID) {
			return block.ID, block.DetailRef
		}
	}
	return 0, nil
}

// UpdateDetails applies an on-demand result only while its original reference still owns this block.
func (v *View) UpdateDetails(id int, reference runrecord.EventReference, detail Block) bool {
	index := sort.Search(len(v.Blocks), func(i int) bool { return v.Blocks[i].ID >= id })
	if index >= len(v.Blocks) || v.Blocks[index].ID != id {
		return false
	}
	block := v.Blocks[index]
	if !v.ToolExpanded(id) || block.DetailRef == nil || *block.DetailRef != reference {
		return false
	}
	block.Details, block.Changes = detail.Text, detail.Changes
	block.DetailPage, block.DetailPages = detail.DetailPage, detail.DetailPages
	return v.Update(id, block)
}

// PageDetails changes the visible original's page while keeping its durable source identity.
func (v *View) PageDetails(delta int) bool {
	if !v.HasOpenTools() {
		return false
	}
	for i := len(v.Blocks) - 1; i >= 0; i-- {
		block := &v.Blocks[i]
		if !v.ToolExpanded(block.ID) || !block.visible || block.DetailPages < 2 || block.DetailRef == nil {
			continue
		}
		next := min(block.DetailPages-1, max(0, block.DetailPage+delta))
		if next == block.DetailPage {
			return false
		}
		before := block.bytes()
		block.DetailPage = next
		block.releaseDetails()
		v.sourceBytes += block.bytes() - before
		v.layoutRevision++
		v.Follow = false
		v.AnchorID, v.AnchorRow = block.ID, 0
		return true
	}
	return false
}
