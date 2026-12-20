// Purpose: Bind a participant to a conversation store and optional Swarm.
// Pattern: Request-scoped endpoint.
// Usage: The runtime joins each live session and closes it on exit.
// Related: internal/agent/channel/delivery.go, internal/agent/board/board.go.
package channel

import (
	"context"

	"github.com/keonho-kim/meca/internal/agent/board"
)

type Actor = board.Actor

type Client struct {
	Scope       string
	ReportTitle string
	Delivered   func(source, target int)
	Actor
	Store    board.Store
	Group    *Group
	Inbox    *Inbox
	Status   func(int) any
	Sent     func(string, []string, string)
	Progress func(string, string, string)
}

func (c *Client) Shared() bool { return c != nil && c.Group != nil }

func (c *Client) Join(ctx context.Context, session, peer string) (*Client, error) {
	a := *c
	a.Session = session
	a.Name = peer
	if peer == "" {
		name, err := c.Store.AgentName(ctx, session)
		if err != nil {
			return nil, err
		}
		a.Name = name
	}
	if a.Group != nil {
		if err := a.listen(ctx); err != nil {
			return nil, err
		}
	}
	return &a, nil
}

// Seal closes the completion race with Send. If delivery won, the owner
// must consume it before finishing. Close also handles aborts.
func (c *Client) Seal() bool { return c.closeInbox(false) }
func (c *Client) Close()     { c.closeInbox(true) }

func (c *Client) closeInbox(force bool) bool {
	if c == nil || c.Inbox == nil {
		return true
	}
	c.Group.delivery.Lock()
	defer c.Group.delivery.Unlock()
	c.Group.mu.Lock()
	defer c.Group.mu.Unlock()
	if c.Group.live[c.Name] == c.Inbox {
		if !force && (c.Inbox.initial || c.Inbox.latest > c.Inbox.cursor) {
			return false
		}
		delete(c.Group.live, c.Name)
	}
	return true
}

func (c *Client) Notifications() <-chan struct{} {
	if c == nil || c.Inbox == nil {
		return nil
	}
	c.Group.mu.Lock()
	defer c.Group.mu.Unlock()
	return c.Inbox.ready
}
