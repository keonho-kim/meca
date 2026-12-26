// Purpose: Deliver small conversation notices and open selected originals on demand.
// Pattern: Peer-owned unread references over the shared, ordered room journal.
// Usage: PollContext receives notices. The peer's serialized Team actions open messages.
// Related: internal/agent/team/inbox.go, internal/agent/team/context_projection.go.
package team

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strconv"

	"github.com/keonho-kim/meca/internal/agent/channel"
	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	"github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/tools/codemode"
)

type mailbox struct {
	reading bool
	opened  []*channel.Notice
	awaited string
	review  discussionReceipt
	unread  []*channel.Notice
	text    string
}

func chatNotice(v *channel.Message) *channel.Notice {
	if v.Notice != nil {
		return v.Notice
	}
	direct := v.Note != nil && (len(v.Note.Mentions) > 0 || v.Note.ReplyAuthor != "" && v.Note.ReplyAuthor != v.From)
	return &channel.Notice{Sequence: v.Sequence, From: v.From, Direct: direct}
}

// Confirm reads after the enclosing script commits. If delivery fails, put
// back just the opened addresses in sequence order, even across sparse threads.
func (m *mailbox) settle(success bool) {
	if !success && len(m.opened) != 0 {
		m.unread = append(m.unread, m.opened...)
		slices.SortFunc(m.unread, func(x, y *channel.Notice) int { return cmp.Compare(x.Sequence, y.Sequence) })
		m.text = ""
		m.review = discussionReceipt{}
	}
	m.opened = nil
	m.reading = false
}

// The amount of injected text depends on the number of audiences, not the
// number or length of posts. Keep the latest address for selective opening.
func (m *mailbox) notice() string {
	if len(m.unread) == 0 || m.text != "" {
		return m.text
	}
	var chat, direct *channel.Notice
	n := 0
	for _, item := range m.unread {
		if item.Direct {
			direct = item
			n++
		} else {
			chat = item
		}
	}
	if n > 0 {
		m.text = fmt.Sprintf("For you: %d unread, latest #%d %s.\n", n, direct.Sequence, direct.From)
	}
	if len(m.unread) > n {
		m.text += fmt.Sprintf("Chat: %d unread, latest #%d %s.\n", len(m.unread)-n, chat.Sequence, chat.From)
	}
	return m.text
}

// Budget for a single tool response, leaving room for the JSON envelope.
// One larger record is still available for processing inside Code Mode.
func messageBudget() channel.PageBudget {
	page := channel.PublicPage(100)
	page.Bytes = codemode.MaxResultBytes / 2
	return page
}

func (m *mailbox) firstFrom(member string) int64 {
	if member != "" {
		for _, n := range m.unread {
			if n.From == member {
				return n.Sequence
			}
		}
	}
	return 0
}

func (p *Peer) open(ctx context.Context, seq int64) (channel.Message, error) {
	r := p.room
	page, err := r.public.Read(ctx, r.options.Store, seq-1, seq, channel.PublicPage(1))
	if err != nil {
		return channel.Message{}, err
	}
	if len(page) != 1 || page[0].Message.Sequence != seq {
		return channel.Message{}, fault.Errorf(diag.TeamPublicNoteDoesNotExistInThis, seq)
	}
	return page[0].Message, nil
}

// Messages opens unread chat by default. Explicit lookup and archive browsing
// share the same public sequence space. A failed page leaves notifications intact.
func (p *Peer) Messages(ctx context.Context, sequence int64, index bool, cursor string) ([]channel.Message, string, error) {
	if err := ctx.Err(); err != nil {
		return nil, "", err
	}
	after, err := messageCursor(cursor)
	if err != nil {
		return nil, "", err
	}
	var page []channel.Message
	var next string
	switch {
	case sequence > 0:
		m, err := p.open(ctx, sequence)
		if err != nil {
			return nil, "", err
		}
		page = []channel.Message{m}
	case index:
		return p.index(ctx, after)
	default:
		page, next, err = p.unreadMessages(ctx, after)
		if err != nil {
			return nil, "", err
		}
	}
	page, next, err = p.resolveForwards(ctx, page, next)
	if err != nil {
		return nil, "", err
	}
	if len(page) > 0 {
		p.opened(page)
	}
	return page, next, nil
}

// Load adjacent unread numbers together. A gap may be a private operation,
// an attachment or a message addressed elsewhere. Never hydrate it here.
func (p *Peer) unreadMessages(ctx context.Context, after int64) ([]channel.Message, string, error) {
	pending := p.mail.unread
	for len(pending) > 0 && pending[0].Sequence <= after {
		pending = pending[1:]
	}
	if len(pending) == 0 {
		return nil, "", nil
	}
	budget := messageBudget()
	page := make([]channel.Message, 0, min(len(pending), budget.Entries))
	for len(pending) > 0 && budget.Entries > 0 && budget.Bytes > 0 {
		count := 1
		for count < min(len(pending), budget.Entries) && pending[count].Sequence == pending[count-1].Sequence+1 {
			count++
		}
		from, to := pending[0].Sequence, pending[count-1].Sequence
		part, err := p.room.public.Read(ctx, p.room.options.Store, from-1, to, budget)
		if err != nil {
			return nil, "", err
		}
		if len(part) == 0 {
			if len(page) == 0 {
				return nil, "", fault.Errorf(diag.TeamPublicNoteDoesNotExistInThis, from)
			}
			break
		}
		for i, v := range part {
			if !v.Message.Discussion || v.Message.Sequence != from+int64(i) {
				return nil, "", fault.Errorf(diag.TeamPublicNoteDoesNotExistInThis, from+int64(i))
			}
			page = append(page, v.Message)
			budget.Bytes -= v.Message.ContextBytes()
		}
		budget.AllowOversizedFirst = false
		budget.Entries -= len(part)
		pending = pending[len(part):]
		if len(part) < count {
			break
		}
	}
	if len(pending) > 0 {
		return page, strconv.FormatInt(page[len(page)-1].Sequence, 10), nil
	}
	return page, "", nil
}

func (p *Peer) opened(page []channel.Message) {
	i := 0
	m := &p.mail
	n := len(m.unread)
	m.unread = slices.DeleteFunc(m.unread, func(v *channel.Notice) bool {
		for i < len(page) && page[i].Sequence < v.Sequence {
			i++
		}
		selected := i < len(page) && page[i].Sequence == v.Sequence
		if selected && m.reading {
			m.opened = append(m.opened, v)
		}
		return selected
	})
	if len(m.unread) == n {
		return
	}
	m.text = ""
	if len(m.unread) == 0 {
		m.unread = nil
	}
	for i := len(page) - 1; i >= 0; i-- {
		v := page[i]
		if !v.Discussion || !v.Attention(p.ID) || v.Note != nil && v.Note.Forward != 0 {
			continue
		}
		p.mail.review = discussionReceipt{v.From, v.Sequence, progressPart(v.Text)}
		break
	}
}
