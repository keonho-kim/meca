// Purpose: Compose history and live blocks into one sparse, event-loop-owned transcript index.
// Pattern: Presentation projection.
// Usage: Chat rendering, scrolling and text selection share chatLayout.
// Related: internal/tui/session/render_chat.go, internal/tui/viewport/window.go.
package session

import (
	"github.com/keonho-kim/meca/internal/tui/composer/queue"
	"github.com/keonho-kim/meca/internal/tui/viewport"
)

type chatProjection struct {
	thinking, stream, tools, status viewport.Block
	layout                          viewport.Transcript
	queue                           queue.Projection
	live                            []*viewport.Block
	focusedID                       int
}

func (a *app) chatLayout(width int) *viewport.Transcript {
	p := &a.chat.chatProjection
	queueAnchor := -1
	if !a.chat.output.Follow && p.queue.Header.Text != "" {
		offset := a.chat.output.AnchorID - p.queue.Header.ID
		if offset >= 0 && offset <= len(p.queue.Entries) {
			queueAnchor = offset
		}
	}
	a.chat.output.Loading = a.language.Text("Loading…")
	p.thinking.Thinking, p.thinking.Markdown, p.thinking.Reasoning = true, true, true
	p.thinking.Details, p.thinking.Summary = a.chat.thinking, a.language.Text("Thinking · collapsed")
	if !a.chat.hasThinking {
		p.thinking.Text, p.thinking.Details = "", ""
	}
	p.stream.Text, p.stream.Markdown = a.chat.stream, true
	a.chat.output.Language = a.language
	p.tools.Text = a.chat.toolActivity.render(a.liveFormatter(), !a.chat.output.LiveExpanded())
	p.tools.Commands = a.chat.toolActivity.batch
	p.tools.Details = ""
	if a.chat.output.LiveExpanded() {
		p.tools.Details = p.tools.Text
	}
	p.status.Text = a.status
	p.queue.Prepare(a.compose.queued.Messages, a.language, a.opts.Vault.RedactionVersion(), a.opts.Vault.Redact)
	next := a.chat.output.Next + 1
	clear(p.live)
	p.live = append(p.live[:0], &p.thinking, &p.stream, &p.tools, &p.status, &p.queue.Header)
	for i := range p.queue.Entries {
		p.live = append(p.live, &p.queue.Entries[i].Block)
	}
	for _, block := range p.live {
		block.ID = next
		next++
	}
	p.focusedID = 0
	if a.compose.queued.Edit != nil {
		p.focusedID = p.queue.Entries[a.compose.queued.Edit.Index].Block.ID
	}
	if queueAnchor >= 0 && len(p.queue.Entries) > 0 {
		// History and live blocks precede these contiguous queue IDs and may grow.
		a.chat.output.AnchorID = p.queue.Header.ID + min(queueAnchor, len(p.queue.Entries))
	}
	p.layout.Prepare(width, &a.chat.output, p.live)
	return &p.layout
}
