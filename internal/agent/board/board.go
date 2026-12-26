// Purpose: Bind posts and completed evidence to their owning conversation and agent.
// Pattern: Request-local collaboration boundary over a durable store.
// Usage: The command layer opens clients, while Code Mode reads or publishes through them.
// Related: internal/storage/sqlite/board.go, internal/agent/channel/delivery.go.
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
	Share []string
	Actor
	Title, Body, Tool, Status, Key string
	Source, Published              int64
}
type Query struct {
	Text   string `json:"query"`
	Author string `json:"author"`
}
type Delivery struct {
	Sequence     int64
	Author, Text string
	Urgent       bool
}
type Store interface {
	BindRecipient(context.Context, string, string) error
	NextDelivery(context.Context, string, int64) (Delivery, error)
	Send(context.Context, Post, []string, bool) (int64, error)
	AgentName(context.Context, string) (string, error)
	BoardPage(context.Context, Actor, Query, int64) (tool.HistoryPage, error)
	ReadPost(context.Context, Actor, int64, tool.HistoryOutput, func() func(string, bool) string) error
}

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
