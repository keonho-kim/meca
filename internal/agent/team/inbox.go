// Purpose: Admit user steering and assemble unread public observations at safe model boundaries.
// Pattern: Bounded receive-cursor projection.
// Usage: The team runner calls Inbox before decisions, tools and post-compaction continuation.
// Related: internal/agent/team/publication.go, internal/agent/run/context_inbox.go.
package team

import (
	"context"
	"fmt"
	"slices"
	"strconv"

	"github.com/keonho-kim/meca/internal/agent/channel"
	"github.com/keonho-kim/meca/internal/agent/model"
	"github.com/keonho-kim/meca/internal/agent/run"
)

// Only an opinion actually delivered to this peer can cover a later handoff.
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
func (p *Peer) Inbox(ctx context.Context) (run.ContextBatch, error) {
	r := p.room
	if err := r.admitUser(); err != nil {
		return run.ContextBatch{}, err
	}
	view := r.workSnapshot()
	through := view.through
	batch := run.ContextBatch{}
	var received discussionReceipt
	bytes := 0
receive:
	for p.Cursor < through {
		page := channel.PublicPage(100)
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
			directedElsewhere := message.Discussion && message.Note != nil && len(message.Note.Mentions) > 0 && !message.Attention(p.ID)
			if !message.Passive && !directedElsewhere && !slices.Contains(message.Omit, p.ID) && (message.From != p.ID || message.OwnContext()) {
				value := observation.Context
				cost := message.ContextBytes()
				if len(batch.Messages) > 0 && cost > channel.PageBytes-bytes {
					break receive
				}
				batch.Messages = append(batch.Messages, value)
				bytes += cost
				if message.Discussion {
					received = discussionReceipt{message.From, message.Sequence, progressPart(message.Text)}
				}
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
	r.mu.Lock()
	if p.Cursor >= through {
		p.receivedView = view
	} else {
		// A bounded receive page cannot use a newer snapshot as if its intervening notes were seen.
		p.receivedView = decisionSnapshot{through: p.Cursor, view: &workProjection{text: model.WorkView{Text: teamOverviewTitle + fmt.Sprintf("Public notes received through #%d. More recent notes remain available with tools.history({action:\"list\",source:\"messages\"}); tools.team({action:\"members\"}) provides current contributions.", p.Cursor)}}}
		batch.Reconsider = true
	}
	if live := r.active[p.ID]; live != nil {
		if received.sequence > 0 {
			live.received = received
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
func (p *Peer) ReadMessages(ctx context.Context, after int64) ([]channel.Message, string, error) {
	r := p.room
	r.mu.Lock()
	through := r.latestPublic
	r.mu.Unlock()
	values, err := r.public.Read(ctx, r.options.Store, after, through, channel.PublicPage(100))
	if err != nil {
		return nil, "", err
	}
	messages := make([]channel.Message, len(values))
	for i, value := range values {
		messages[i] = value.Message
	}
	var cursor string
	if len(messages) > 0 && messages[len(messages)-1].Sequence < through {
		cursor = strconv.FormatInt(messages[len(messages)-1].Sequence, 10)
	}
	return messages, cursor, nil
}
