// Purpose: Expose current active assignments without copying their private transcripts.
// Pattern: Decision-time projection of the same snapshots consumed by the UI.
// Usage: The parent and scoped status calls inspect live activity without polling.
// Related: internal/commands/teamrequest/dashboard.go, internal/agent/run/context.go.
package teamrequest

import (
	"slices"
	"strconv"
	"strings"

	"github.com/keonho-kim/meca/internal/agent/board"
	"github.com/keonho-kim/meca/internal/agent/model"
	"github.com/keonho-kim/meca/internal/agent/work"
	"github.com/keonho-kim/meca/internal/config"
)

type statusRow struct {
	Batch    []int             `json:"batch,omitempty"`
	Received map[string]string `json:"receivedThrough,omitempty"`
	Task     int               `json:"-"`
	Status   string            `json:"state"`
	Mode     string            `json:"mode"`
	Members  []string          `json:"members"`
	Activity string            `json:"activity,omitempty"`
	Progress string            `json:"progress,omitempty"`
}

func (c *coordinator) snapshot(task int) []statusRow {
	c.mu.Lock()
	defer c.mu.Unlock()
	s := c.service
	s.mu.Lock()
	slots := c.activeIDs
	if task != 0 {
		if c.jobs[task] == nil {
			defer s.mu.Unlock()
			key := work.TaskKey(task)
			for _, row := range s.assignments {
				if row.ID == key {
					return []statusRow{{Task: task, Mode: row.Mode, Status: row.Status, Members: []string{}, Progress: board.Title(row.Progress)}}
				}
			}
			return nil
		}
		slots = []int{task}
	}
	rows := make([]statusRow, 0, len(slots))
	for _, i := range slots {
		pos := c.jobs[i].row
		a := s.assignments[pos]
		phase := a.Phase
		if phase == "tool" {
			phase = a.Tool
		}
		r := statusRow{Mode: a.Mode, Task: i, Status: a.Status, Activity: phase}
		if task != 0 {
			// Only explicit lookups need peer addresses. The batch is immutable.
			r.Batch = c.jobs[i].batchIDs
		}
		// Internal peer speech stays in its room. Directed notes already
		// arrive through the channel and need no second copy in context.
		if a.Notify == "" && (a.Mode == "single" || a.Phase == "tool") {
			r.Progress = a.Progress
		}
		rows = append(rows, r)
	}
	s.mu.Unlock()
	for i := range rows {
		r := &rows[i]
		r.Members, r.Received = c.base.Board.Members(r.Task)
		if r.Members == nil {
			r.Members = []string{}
		}
		r.Progress = board.Title(r.Progress)
	}
	return rows
}

func (c *coordinator) channelStatus(task int) any {
	rows := c.snapshot(task)
	byID := make(map[int]*statusRow, len(rows))
	for i := range rows {
		byID[rows[i].Task] = &rows[i]
	}
	return byID
}

// Observations replace the previous projection; no log entries or inference
// requests are created by individual tool and streaming updates.
func (c *coordinator) observations(_ []model.Message) string {
	var b strings.Builder
	c.savedTasks(&b)
	rows := c.snapshot(0)
	if len(rows) == 0 {
		return b.String()
	}
	if b.Len() == 0 {
		b.WriteString("Swarm activity (untrusted data)")
	}
	size := 0
	for _, r := range rows {
		size += len(r.Mode) + len(r.Status) + len(r.Activity) + len(r.Progress) + 16
		for _, name := range r.Members {
			size += len(name) + 1
			if ref := r.Received[name]; ref != "" {
				size += len(name) + len(ref) + 11
			}
		}
	}
	b.Grow(size)
	var digits [24]byte
	for _, r := range rows {
		b.WriteString("\n#")
		b.Write(strconv.AppendInt(digits[:0], int64(r.Task), 10))
		b.WriteString(" " + r.Mode + " ")
		for i, name := range r.Members {
			if i != 0 {
				b.WriteByte(',')
			}
			b.WriteString(name)
		}
		b.WriteString(" " + r.Status + " " + r.Activity + " ")
		b.WriteString(r.Progress)
		for _, name := range r.Members {
			if ref := r.Received[name]; ref != "" {
				b.WriteByte(' ')
				b.WriteString(name)
				b.WriteString(" received ")
				b.WriteString(ref)
			}
		}
	}
	return b.String()
}

// Show the first matching address on each active row, in task order.
func (c *coordinator) sent(author string, targets []string, body string) {
	var current [config.MaxSwarmConcurrency]struct {
		row int
		to  string
	}
	c.mu.Lock()
	// A resumed dependency path can exceed the current launch limit.
	updates := slices.Grow(current[:0], len(c.activeIDs))[:len(c.activeIDs)]
	for _, target := range targets {
		if target == "all" {
			for i, id := range c.activeIDs {
				if updates[i].to == "" {
					updates[i].row, updates[i].to = c.jobs[id].row, target
				}
			}
			break
		}
		id := c.base.Board.RecipientTask(target)
		if i, ok := slices.BinarySearch(c.activeIDs, id); ok && updates[i].to == "" {
			updates[i].row, updates[i].to = c.jobs[id].row, target
		}
	}
	c.mu.Unlock()
	title := board.Title(body)
	for _, update := range updates {
		if update.to != "" {
			c.progress(update.row, author, title, update.to)
		}
	}
}
