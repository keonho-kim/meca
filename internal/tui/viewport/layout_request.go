// Purpose: Prepare one visible expanded block outside terminal mutation and reject stale results.
// Pattern: Immutable calculation request with event-loop result admission.
// Usage: The existing session detail worker prepares PendingLayout and applies it on receipt.
// Related: internal/tui/viewport/deferred.go, internal/tui/session/detail_layout.go.
package viewport

import (
	"context"
	"sort"
)

// LayoutRequest borrows immutable source; only its calculation worker owns scratch.
type LayoutRequest struct {
	key                 blockKey
	start, count, after int
	follow              bool
	live                bool
}

// PreparedLayout transfers one completed calculation back to the terminal loop.
type PreparedLayout struct {
	request LayoutRequest
	block   Block
}

func (r LayoutRequest) SourceBytes() int { return len(r.key.text) }

func (r LayoutRequest) Matches(other *LayoutRequest) bool {
	if other == nil || r.key != other.key || r.follow != other.follow || r.live != other.live {
		return false
	}
	if r.follow {
		return r.after == other.after
	}
	margin := min(r.count, 64)
	return other.start >= r.start-margin && other.start+other.count <= r.start+r.count+margin
}

func (t *Transcript) PendingLayout() *LayoutRequest {
	for i := range t.visible {
		index := i
		if t.view.Follow {
			index = len(t.visible) - 1 - i
		}
		block := t.visible[index]
		l := &block.layout
		if l.pending && l.failure == "" {
			return &LayoutRequest{key: l.key, start: l.requestStart, count: l.requestCount,
				after:  max(0, l.total-l.trim-l.requestStart-l.requestCount),
				follow: t.view.Follow && t.windowStart+t.windowCount == t.total, live: block.live}
		}
	}
	return nil
}

func (r LayoutRequest) Prepare(ctx context.Context) (PreparedLayout, error) {
	if err := ctx.Err(); err != nil {
		return PreparedLayout{}, err
	}
	k := r.key
	b := Block{Text: k.text, ID: k.id, Markdown: k.markdown, Thinking: k.thinking, Centered: k.centered, SpaceAfter: k.spaceAfter, Changes: k.changes}
	b.live = r.live
	count := b.Count(k.width)
	if err := ctx.Err(); err != nil {
		return PreparedLayout{}, err
	}
	start := min(r.start, max(0, count-r.count))
	if r.follow {
		start = max(0, count-r.after-r.count)
	}
	// Keep adjacent rows when a large layout must discard its parser.
	margin := min(r.count, 64)
	end := min(count, start+r.count+margin)
	start = max(0, start-margin)
	rows := b.Window(k.width, start, end-start)
	if err := ctx.Err(); err != nil {
		return PreparedLayout{}, err
	}
	clipped := b.cacheBytes() > displayCacheBudget/2
	if clipped {
		rows = cloneRows(rows)
		b.releaseParsed()
	}
	b.layout.window = &blockRows{start: start, rows: rows, clippedCopy: clipped}
	return PreparedLayout{request: r, block: b}, nil
}

func (t *Transcript) ApplyLayout(result PreparedLayout) bool {
	block := t.layoutTarget(result.request.key)
	if block == nil {
		return false
	}
	if block.live != result.request.live {
		return false
	}
	block.layout, block.stream = result.block.layout, result.block.stream
	t.layoutChanged(block.ID)
	return true
}

func (t *Transcript) FailLayout(request LayoutRequest, message string) bool {
	block := t.layoutTarget(request.key)
	if block == nil {
		return false
	}
	block.layout.pending, block.layout.failure = true, message
	block.layout.window = nil
	t.layoutChanged(block.ID)
	return true
}

func (t *Transcript) layoutChanged(id int) {
	if id <= t.view.Next && (t.view.dirtyID == 0 || id < t.view.dirtyID) {
		t.view.dirtyID = id
	}
	t.rows = nil
}

func (t *Transcript) layoutTarget(key blockKey) *Block {
	if t.view == nil || t.width != key.width {
		return nil
	}
	history := t.view.Blocks
	i := sort.Search(len(history), func(i int) bool { return history[i].ID >= key.id })
	var block *Block
	if i < len(history) && history[i].ID == key.id {
		block = &history[i]
	} else {
		for _, live := range t.live {
			if live.ID == key.id {
				block = live
				break
			}
		}
	}
	if block == nil || block.key(t.width) != key {
		return nil
	}
	if block.Reasoning && t.view.AutoCollapseThinking || !block.Reasoning && block.Details != "" && !t.view.ToolExpanded(block.ID) && !block.live {
		return nil
	}
	return block
}
