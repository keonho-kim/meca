// Purpose: Route Swarm traffic to live agents or an assignment waiting for admission.
// Pattern: Request-owned directory with durable messages and coalesced wake signals.
// Usage: The scheduler registers task numbers and clients bind authenticated sessions.
// Related: internal/agent/channel/client.go, internal/storage/sqlite/channel.go.
package channel

import (
	"context"
	"maps"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/keonho-kim/meca/internal/agent/board"
	"github.com/keonho-kim/meca/internal/agent/work"
	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	"github.com/keonho-kim/meca/internal/diagnostics/fault"
)

type Group struct {
	// delivery serializes durable sends with membership changes. Readers
	// and cursor acknowledgements need only the short state lock.
	delivery   sync.Mutex
	mu         sync.Mutex
	live       map[string]*Inbox
	pending    map[int]string
	queuedTeam map[int]string
	received   map[int]map[string]string
}

type Inbox struct {
	Actor
	ready                  chan struct{}
	cursor, latest, urgent int64
	initial                bool
}

func (g *Group) Queue(task int) {
	g.delivery.Lock()
	defer g.delivery.Unlock()
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.pending == nil {
		g.pending = make(map[int]string)
	}
	g.pending[task] = work.TaskKey(task)
}

func (g *Group) Finish(task int) map[string]string {
	g.delivery.Lock()
	defer g.delivery.Unlock()
	g.mu.Lock()
	defer g.mu.Unlock()
	delete(g.pending, task)
	delete(g.queuedTeam, task)
	seen := g.received[task]
	delete(g.received, task)
	return seen
}

func (c *Client) listen(ctx context.Context) error {
	g := c.Group
	g.delivery.Lock()
	defer g.delivery.Unlock()
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.live == nil {
		g.live = make(map[string]*Inbox)
	}
	if key := g.pending[c.Task]; key != "" && c.Branch != c.Session {
		if g.queuedTeam == nil {
			g.queuedTeam = map[int]string{}
		}
		g.queuedTeam[c.Task] = key
	}
	key := g.pending[c.Task]
	if key == "" {
		key = g.queuedTeam[c.Task]
	}
	if key != "" {
		g.mu.Unlock()
		err := c.Store.BindRecipient(ctx, key, c.Session)
		g.mu.Lock()
		if err != nil {
			return err
		}
	}
	delete(g.pending, c.Task)
	c.Inbox = &Inbox{Actor: c.Actor, ready: make(chan struct{}), initial: true}
	g.live[c.Name] = c.Inbox
	return nil
}

func (c *Client) Members(task int) ([]string, map[string]string) {
	g := c.Group
	g.mu.Lock()
	defer g.mu.Unlock()
	var names []string
	for _, in := range g.live {
		if in.Task == task {
			names = append(names, in.Name)
		}
	}
	slices.Sort(names)
	return names, maps.Clone(g.received[task])
}

type Receipt struct {
	Status  string `json:"status,omitempty"`
	Ref     string `json:"ref,omitempty"`
	Count   int    `json:"count"`
	Current any    `json:"current,omitempty"`
}

// A numeric address resolves to all current peers, or to the initial recipients of
// a queued task. An address list is accepted as one unit, never partially.
func (c *Client) Send(ctx context.Context, key string, to []string, body string, share ...string) (Receipt, error) {
	return c.send(ctx, key, to, body, true, share...)
}

// Report stores normal milestones without scheduling a parent inference.
func (c *Client) Report(ctx context.Context, key, body string, decision bool, share ...string) (Receipt, error) {
	return c.send(ctx, key, []string{"parent"}, body, decision, share...)
}

// Share sends evidence to one other assignment. It cannot steer work or wake the parent.
func (c *Client) Share(ctx context.Context, key, body string, task int, share ...string) (Receipt, error) {
	if c.Task <= 0 || task <= 0 || task == c.Task {
		return Receipt{}, fault.Errorf(diag.BoardInvalidPost)
	}
	r, err := c.send(ctx, key, []string{strconv.Itoa(task)}, body, false, share...)
	if err == nil && r.Count > 0 && c.Delivered != nil {
		c.Delivered(c.Task, task)
	}
	return r, err
}

func (c *Client) send(ctx context.Context, key string, to []string, body string, wake bool, share ...string) (Receipt, error) {
	if len(to) == 0 || strings.TrimSpace(body) == "" {
		return Receipt{}, fault.Errorf(diag.BoardInvalidPost)
	}
	g := c.Group
	g.delivery.Lock()
	defer g.delivery.Unlock()
	g.mu.Lock()
	defer g.mu.Unlock()
	targets := make(map[string]*Inbox)
	var pendingTeam string
	for _, name := range to {
		task, _ := strconv.Atoi(name)
		if c.Task != 0 && name != "parent" && (wake || task <= 0 || task == c.Task) || c.Task == 0 && name == "parent" || name == "" {
			return Receipt{}, fault.Errorf(diag.BoardInvalidPost)
		}
		found := false
		for _, in := range g.live {
			if in == c.Inbox {
				continue
			}
			if name == in.Name || name == "parent" && in.Task == 0 || name == "all" && in.Task != 0 || task > 0 && task == in.Task {
				targets[in.Session] = in
				found = true
			}
		}
		for n, addr := range g.pending {
			if n == task || name == "all" {
				targets[addr] = nil
				found = true
			}
		}
		if !found {
			return Receipt{Status: "unavailable"}, nil
		}
		// A directed sibling report addresses the task, even while its
		// initial peers are still joining. Keep a durable task address for
		// late joins without counting it as another live recipient.
		if !wake && c.Task > 0 && task > 0 {
			pendingTeam = g.queuedTeam[task]
		}
	}
	n := len(targets)
	if pendingTeam != "" {
		n++
	}
	recipients := make([]string, 0, n)
	for id := range targets {
		recipients = append(recipients, id)
	}
	if pendingTeam != "" {
		recipients = append(recipients, pendingTeam)
	}
	p := board.Post{Actor: c.Actor, Share: share, Tool: "channel", Title: board.Title(body), Body: body, Key: c.Session + "/channel/" + key}
	g.mu.Unlock()
	id, err := c.Store.Send(ctx, p, recipients, c.Task == 0)
	g.mu.Lock()
	if err != nil {
		return Receipt{}, err
	}
	for _, in := range targets {
		if in == nil || in.cursor >= id {
			continue
		}
		in.latest = max(id, in.latest)
		if wake {
			in.urgent = max(in.urgent, id)
			// Wake all parallel observations. Only committed admission rearms the signal.
			select {
			case <-in.ready:
			default:
				close(in.ready)
			}
		}
	}
	return Receipt{Status: "queued", Count: len(targets), Ref: board.RefPrefix + strconv.FormatInt(id, 10)}, nil
}

func (c *Client) Unread() bool {
	if !c.Shared() {
		return false
	}
	c.Group.mu.Lock()
	defer c.Group.mu.Unlock()
	return c.Inbox.initial || c.Inbox.latest > c.Inbox.cursor
}

func (c *Client) Urgent() bool {
	if !c.Shared() || c.Task == 0 {
		return false
	}
	c.Group.mu.Lock()
	defer c.Group.mu.Unlock()
	return c.Inbox.initial || c.Inbox.urgent > c.Inbox.cursor
}
