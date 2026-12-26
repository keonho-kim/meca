// Purpose: Resolve a conversation thread or an explicitly opened forward.
// Pattern: Scoped selection over the same public timeline as ordinary chat.
// Usage: Team Code Mode reads use public message numbers, never session IDs.
// Related: internal/agent/team/messages.go, internal/storage/sqlite/team_messages.go.
package team

import (
	"context"
	"strconv"

	"github.com/keonho-kim/meca/internal/agent/channel"
	"github.com/keonho-kim/meca/internal/agent/tool"
	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	"github.com/keonho-kim/meca/internal/diagnostics/fault"
)

func messageCursor(cursor string) (int64, error) {
	if cursor == "" {
		return 0, nil
	}
	offset, err := strconv.ParseInt(cursor, 10, 64)
	if err != nil || offset <= 0 {
		var issues tool.ArgumentError
		issues.Add("cursor", "the preceding page's nextCursor", "invalid")
		return 0, issues.Err()
	}
	return offset, nil
}

// Thread admits only the records that were returned. Unrelated chat between
// two replies stays unread. A filtered selection cannot fill the log window.
func (p *Peer) Thread(ctx context.Context, thread int64, cursor string) ([]channel.Message, string, error) {
	after, err := messageCursor(cursor)
	if err != nil {
		return nil, "", err
	}
	r := p.room
	r.mu.Lock()
	through := r.latestPublic
	r.mu.Unlock()
	if thread <= 0 || thread > through || after > through {
		return nil, "", fault.Errorf(diag.TeamPublicNoteDoesNotExistInThis, thread)
	}
	budget := messageBudget()
	budget.Thread = thread
	page, err := r.public.Select(ctx, r.options.Store, after, through, budget)
	if err != nil {
		return nil, "", err
	}
	if len(page) == 0 {
		if after == 0 {
			return nil, "", fault.Errorf(diag.TeamPublicNoteDoesNotExistInThis, thread)
		}
		return nil, "", nil
	}
	p.opened(page)
	var next string
	if last := page[len(page)-1]; last.MoreReplies {
		next = strconv.FormatInt(last.Sequence, 10)
	}
	return page, next, nil
}

// Browsing history keeps a small link. Opening a notification or selecting
// its number returns the original text with the forwarding peer identified.
func (p *Peer) resolveForwards(ctx context.Context, page []channel.Message, next string) ([]channel.Message, string, error) {
	budget := messageBudget()
	size := 0
	for i := range page {
		m := &page[i]
		if n := m.Note; n != nil && n.Forward != 0 {
			if n.Forward >= m.Sequence {
				return nil, "", fault.Errorf(diag.TeamPublicNoteDoesNotExistInThis, n.Forward)
			}
			source, err := p.open(ctx, n.Forward)
			if err != nil {
				return nil, "", err
			}
			if source.From != n.ForwardAuthor {
				return nil, "", fault.Errorf(diag.TeamPublicNoteDoesNotExistInThis, n.Forward)
			}
			m.Text = source.Text
		}
		cost := m.ContextBytes()
		if !budget.Fits(i, size, cost) {
			return page[:i], strconv.FormatInt(page[i-1].Sequence, 10), nil
		}
		size += cost
	}
	return page, next, nil
}

func (p *Peer) index(ctx context.Context, after int64) ([]channel.Message, string, error) {
	r := p.room
	r.mu.Lock()
	through := r.latestPublic
	r.mu.Unlock()
	budget := messageBudget()
	budget.Index = true
	messages, err := r.public.Select(ctx, r.options.Store, after, through, budget)
	if err != nil {
		return nil, "", err
	}
	var cursor string
	if len(messages) > 0 && messages[len(messages)-1].Sequence < through {
		cursor = strconv.FormatInt(messages[len(messages)-1].Sequence, 10)
	}
	return messages, cursor, nil
}
