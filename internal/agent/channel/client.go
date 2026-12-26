// Purpose: Bind a participant to a conversation store and optional Swarm.
// Pattern: Request-scoped endpoint.
// Usage: The runtime joins each live session and closes it on exit.
// Related: internal/agent/channel/delivery.go, internal/agent/board/board.go.
package channel

import (
	"context"
	"maps"
	"slices"
	"strconv"
	"strings"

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

func compareMember(in *Inbox, name string) int { return strings.Compare(in.Name, name) }

func (c *Client) listen(ctx context.Context) error {
	g := c.Group
	g.delivery.Lock()
	defer g.delivery.Unlock()
	if row := g.tasks[c.Task]; row != nil && row.address != "" {
		if err := c.Store.BindRecipient(ctx, row.address, c.Session); err != nil {
			return err
		}
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	row := g.taskLocked(c.Task)
	if row.pending && c.Branch == c.Session {
		row.address = ""
	}
	row.pending = false
	if g.live == nil {
		g.live = make(map[string]*Inbox)
	}
	if previous := g.live[c.Name]; previous != nil {
		g.removeLocked(previous)
	}
	c.Inbox = &Inbox{Actor: c.Actor, ready: make(chan struct{}), initial: true}
	g.live[c.Name] = c.Inbox
	i, _ := slices.BinarySearchFunc(row.members, c.Name, compareMember)
	row.members = slices.Insert(row.members, i, c.Inbox)
	return nil
}

func (g *Group) removeLocked(in *Inbox) {
	delete(g.live, in.Name)
	row := g.tasks[in.Task]
	i, _ := slices.BinarySearchFunc(row.members, in.Name, compareMember)
	row.members = slices.Delete(row.members, i, i+1)
}

func (c *Client) Members(task int) ([]string, map[string]string) {
	g := c.Group
	g.mu.Lock()
	defer g.mu.Unlock()
	row := g.tasks[task]
	if row == nil {
		return nil, nil
	}
	names := make([]string, len(row.members))
	for i, in := range row.members {
		names[i] = in.Name
	}
	return names, maps.Clone(row.received)
}

// RecipientTask resolves a live name or a task number for the sender's dashboard.
func (c *Client) RecipientTask(target string) int {
	g := c.Group
	g.mu.Lock()
	in := g.live[target]
	g.mu.Unlock()
	if in != nil {
		return in.Task
	}
	task, _ := strconv.Atoi(target)
	return task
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
		c.Group.removeLocked(c.Inbox)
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
