// Purpose: Route Swarm traffic to live agents or an assignment waiting for admission.
// Pattern: Request-owned directory with durable messages and coalesced wake signals.
// Usage: The scheduler registers task numbers and clients bind authenticated sessions.
// Related: internal/agent/channel/client.go, internal/storage/sqlite/channel.go.
package channel

import (
	"context"
	"strconv"
	"strings"
	"sync"

	"github.com/keonho-kim/meca/internal/agent/board"
	"github.com/keonho-kim/meca/internal/agent/work"
	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	"github.com/keonho-kim/meca/internal/diagnostics/fault"
)

type Group struct {
	// Membership writers take delivery then mu. A sender needs only delivery
	// until commit. Observations and cursor acknowledgements need only mu.
	delivery sync.Mutex
	mu       sync.Mutex
	live     map[string]*Inbox
	tasks    map[int]*taskInbox
}

// One address survives the initial join only for Teams. Directed evidence
// can still reach peers that join after the first member starts.
type taskInbox struct {
	address  string
	pending  bool
	members  []*Inbox
	received map[string]string
}

type Inbox struct {
	Actor
	ready                  chan struct{}
	cursor, latest, urgent int64
	initial                bool
}

func (g *Group) taskLocked(task int) *taskInbox {
	if g.tasks == nil {
		g.tasks = make(map[int]*taskInbox)
	}
	row := g.tasks[task]
	if row == nil {
		row = &taskInbox{}
		g.tasks[task] = row
	}
	return row
}

func (g *Group) Queue(task int) {
	g.delivery.Lock()
	defer g.delivery.Unlock()
	g.mu.Lock()
	defer g.mu.Unlock()
	row := g.taskLocked(task)
	row.pending, row.address = true, work.TaskKey(task)
}

func (g *Group) Finish(task int) map[string]string {
	g.delivery.Lock()
	defer g.delivery.Unlock()
	g.mu.Lock()
	defer g.mu.Unlock()
	row := g.tasks[task]
	if row == nil {
		return nil
	}
	seen := row.received
	if len(row.members) == 0 {
		delete(g.tasks, task)
	} else {
		*row = taskInbox{members: row.members}
	}
	return seen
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
	// Membership and addressing stay fixed under delivery. Leave the state
	// lock available for cursor commits, observations and notification checks.
	capacity := min(len(to), len(g.live))
	if to[0] == "all" {
		capacity = len(g.live)
	}
	targets := make(map[string]*Inbox, capacity)
	var pendingTeam string
	broadcast := false
	for _, name := range to {
		if name == "" || c.Task == 0 && name == "parent" || c.Task != 0 && wake && name != "parent" {
			return Receipt{}, fault.Errorf(diag.BoardInvalidPost)
		}
		if c.Task == 0 {
			if name == "all" {
				if broadcast {
					continue
				}
				broadcast = true
				for task, row := range g.tasks {
					if task == 0 {
						continue
					}
					for _, in := range row.members {
						targets[in.Session] = in
					}
					if row.pending {
						targets[row.address] = nil
					}
				}
				if len(targets) == 0 {
					return Receipt{Status: "unavailable"}, nil
				}
				continue
			}
			if in := g.live[name]; in != nil && in != c.Inbox {
				targets[in.Session] = in
				continue
			}
		}
		task := 0
		if name != "parent" {
			var err error
			task, err = strconv.Atoi(name)
			if c.Task != 0 && (task <= 0 || task == c.Task) {
				return Receipt{}, fault.Errorf(diag.BoardInvalidPost)
			}
			if err != nil || task <= 0 {
				return Receipt{Status: "unavailable"}, nil
			}
		}
		row := g.tasks[task]
		if row == nil || !row.pending && len(row.members) == 0 {
			return Receipt{Status: "unavailable"}, nil
		}
		for _, in := range row.members {
			targets[in.Session] = in
		}
		if row.pending {
			targets[row.address] = nil
		} else if !wake && c.Task > 0 && task > 0 {
			// Late Team peers bind the task address without increasing the live count.
			pendingTeam = row.address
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
	id, err := c.Store.Send(ctx, p, recipients, c.Task == 0)
	if err != nil {
		return Receipt{}, err
	}
	g.mu.Lock()
	defer g.mu.Unlock()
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
