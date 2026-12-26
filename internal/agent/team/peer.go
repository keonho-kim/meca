// Purpose: Expose one model-facing peer identity, receive cursor and shared-room admission facts.
// Pattern: Peer-owned cursor with room-owned synchronized state.
// Usage: Private peer composition supplies these methods to the ordinary model loop.
// Related: internal/agent/team/inbox.go, internal/agent/team/membership.go.
package team

import (
	"github.com/keonho-kim/meca/internal/agent/channel"
	"github.com/keonho-kim/meca/internal/agent/model"
)

type Peer struct {
	Swarm                *channel.Client
	presentation         string
	ID                   string
	Cursor               int64
	UserSequence         int64
	DecisionCursor       int64
	DecisionUserSequence int64
	receivedView         decisionSnapshot
	decisionView         decisionSnapshot
	contextView          *workProjection
	contextCovered       []bool
	coverageScratch      []bool
	contextText          model.WorkView
	contextNotice        string
	mail                 mailbox
	room                 *Room
}

func (p *Peer) InitialCursor() int64 { return max(0, p.room.firstMessage-1) }

// Notifications coalesces room changes. Only unread input requires inference.
func (p *Peer) Notifications() <-chan struct{} {
	p.room.mu.Lock()
	defer p.room.mu.Unlock()
	return p.room.active[p.ID].wake
}
