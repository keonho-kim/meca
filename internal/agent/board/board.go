// Purpose: Bind posts and completed evidence to their owning conversation and agent.
// Pattern: Request-local collaboration boundary over a durable store.
// Usage: The command layer opens clients, while Code Mode reads or publishes through them.
// Related: internal/storage/sqlite/board.go, internal/agent/board/inbox.go.
package board

import (
	"context"
	"strings"

	"github.com/keonho-kim/meca/internal/agent/tool"
)

// RefPrefix separates scoped post handles from the session's original event sequence.
const RefPrefix = "b"

type Actor struct {
	Task                         int
	Name, Session, Space, Branch string
}
type Post struct {
	Actor
	Title, Body, Tool, Status, Key string
	Source, Parent                 int64
}
type Query struct {
	Text   string `json:"query"`
	Author string `json:"author"`
	Parent int64  `json:"parent"`
}
type Store interface {
	AgentName(context.Context, string) (string, error)
	PublishPost(context.Context, Post) (int64, error)
	BoardPage(context.Context, Actor, Query, int64) (tool.HistoryPage, error)
	ReadPost(context.Context, Actor, int64, tool.HistoryOutput, func() func(string, bool) string) error
}
type Client struct {
	ReportTitle string
	Actor
	Store    Store
	Group    *Group
	Inbox    *Inbox
	Progress func(string, string, string)
}

func (c *Client) Shared() bool { return c != nil && c.Group != nil }

// One-line titles are presentation data, never a command to execute.
func Title(text string) string {
	text, _, _ = strings.Cut(strings.TrimSpace(text), "\n")
	for i := range text {
		if i >= 160 {
			return text[:i] + "…"
		}
	}
	return strings.Clone(text)
}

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
		a.Inbox = a.Group.listen(a.Actor)
	}
	return &a, nil
}

func (c *Client) Close() {
	if c != nil && c.Inbox != nil {
		c.Group.mu.Lock()
		if c.Group.live[c.Name] == c.Inbox {
			delete(c.Group.live, c.Name)
		}
		c.Group.mu.Unlock()
	}
}
