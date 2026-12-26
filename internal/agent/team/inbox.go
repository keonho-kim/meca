// Purpose: Admit steering, chat notices and work evidence at safe model boundaries.
// Pattern: Bounded receive-cursor projection.
// Usage: The team runner calls PollContext before decisions, tools and post-compaction continuation.
// Related: internal/agent/team/publication.go, internal/agent/run/context_inbox.go.
package team

import (
	"context"
	"fmt"
	"slices"

	"github.com/keonho-kim/meca/internal/agent/channel"
	"github.com/keonho-kim/meca/internal/agent/model"
	"github.com/keonho-kim/meca/internal/agent/run"
)

// Only a message the peer opened can cover a later handoff.
type discussionReceipt struct {
	from     string
	sequence int64
	digest   [32]byte
}

func (r *Room) admitUser() error {
	if r.options.PollSteering == nil {
		return nil
	}
	r.inputMu.Lock()
	defer r.inputMu.Unlock()
	r.mu.Lock()
	finished := r.finished
	r.mu.Unlock()
	if finished {
		return nil
	}
	for _, text := range r.options.PollSteering() {
		value, err := r.publish(channel.Message{From: "user", Text: text})
		if err != nil {
			return err
		}
		r.mu.Lock()
		r.input = value.Text
		r.mu.Unlock()
	}
	return nil
}

// PollContext receives pending events before a decision or before accepting
// an answer. A teammate can finish while this model is already answering.
func (p *Peer) PollContext(ctx context.Context, answer string) (run.ContextBatch, error) {
	r := p.room
	if err := r.admitUser(); err != nil {
		return run.ContextBatch{}, err
	}
	view := r.workSnapshot()
	through := view.through
	batch := run.ContextBatch{}
	var identicalHandoff bool
	bytes := 0
receive:
	for p.Cursor < through {
		before := len(p.mail.unread)
		unread, upto := r.public.AppendNotices(p.Cursor, through, p.ID, p.mail.unread)
		if upto > p.Cursor {
			if len(unread) > before {
				p.mail.unread = unread
				p.mail.text = ""
			}
			p.Cursor, batch.Cursor = upto, upto
			identicalHandoff = false
			if upto == through {
				break
			}
		}
		page := channel.PublicPage(100)
		page.Notices = true
		page.Bytes -= bytes
		page.AllowOversizedFirst = len(batch.Messages) == 0
		messages, err := r.public.Read(ctx, r.options.Store, p.Cursor, through, page)
		if err != nil {
			return batch, err
		}
		if len(messages) == 0 {
			break
		}
		for _, observation := range messages {
			message := observation.Message
			// Only a sole, byte-identical contribution can corroborate an
			// in-flight answer. Any intervening event requires normal review.
			identicalHandoff = answer != "" && p.Cursor == p.DecisionCursor && message.FromStream &&
				message.From != p.ID && message.Text == answer
			if message.Discussion {
				if message.Attention(p.ID) {
					p.mail.unread = append(p.mail.unread, chatNotice(&message))
					p.mail.text = ""
				}
			} else if !message.Passive && !slices.Contains(message.Omit, p.ID) && (message.From != p.ID || message.OwnContext()) {
				value := observation.Context
				cost := message.ContextBytes()
				if len(batch.Messages) > 0 && cost > channel.PageBytes-bytes {
					break receive
				}
				batch.Messages = append(batch.Messages, value)
				bytes += cost
				if message.From == "user" {
					batch.Objective = message.Text
					p.UserSequence = message.Sequence
				}
			}
			p.Cursor = message.Sequence
			batch.Cursor = message.Sequence
		}
		if bytes >= channel.PageBytes {
			break
		}
	}
	// A named wait opts into the matching reply only. Another sender's
	// concurrent notification cannot satisfy that selection.
	if seq := p.mail.firstFrom(p.mail.awaited); seq > 0 {
		reply, err := p.open(ctx, seq)
		if err != nil {
			return batch, err
		}
		if len(batch.Messages) == 0 || reply.ContextBytes() <= channel.PageBytes-bytes {
			batch.Messages = append(batch.Messages, reply.Context())
			batch.Cursor = p.Cursor
			p.opened([]channel.Message{reply})
		}
	}
	p.mail.awaited = ""
	r.mu.Lock()
	if p.Cursor >= through {
		p.receivedView = view
	} else {
		// A bounded receive page cannot use a newer snapshot as if its intervening notes were seen.
		p.receivedView = decisionSnapshot{through: p.Cursor, view: &workProjection{text: model.WorkView{Text: teamOverviewTitle + fmt.Sprintf("Team updates through #%d. Use tools.team({action:\"messages\"}) for unread messages and tools.team({action:\"members\"}) for current work.", p.Cursor)}}}
		batch.Reconsider = true
	}
	if live := r.active[p.ID]; live != nil {
		if identicalHandoff && !batch.Reconsider && p.Cursor == through && live.attention == through && r.latestPublic == through && len(batch.Messages) == 1 {
			// FromStream requests attention only for the final handoff.
			// A later publication can still invalidate this answer in AfterAnswer.
			live.attention = p.DecisionCursor
		}
		batch.Reconsider = batch.Reconsider || live.attention > p.DecisionCursor && live.attention <= p.Cursor
	}
	if r.latestUser <= p.Cursor {
		p.UserSequence = max(p.UserSequence, r.latestUser)
	}
	batch.UserSequence = p.UserSequence
	r.mu.Unlock()
	return batch, nil
}
