// Purpose: Expose current active assignments without copying their private transcripts.
// Pattern: Decision-time projection of the same snapshots consumed by the UI.
// Usage: The parent and scoped status calls inspect live activity without polling.
// Related: internal/commands/teamrequest/dashboard.go, internal/agent/run/context.go.
package teamrequest

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/keonho-kim/meca/internal/agent/board"
	"github.com/keonho-kim/meca/internal/agent/model"
	"github.com/keonho-kim/meca/internal/agent/work"
)

type statusRow struct {
	Batch    []int             `json:"batch,omitempty"`
	Received map[string]string `json:"receivedThrough,omitempty"`
	row      int
	Task     int      `json:"-"`
	Status   string   `json:"state"`
	Mode     string   `json:"mode"`
	Members  []string `json:"members"`
	Activity string   `json:"activity,omitempty"`
	Progress string   `json:"progress,omitempty"`
}

func (c *coordinator) snapshot(task int) []statusRow {
	c.mu.Lock()
	defer c.mu.Unlock()
	s := c.service
	s.mu.Lock()
	defer s.mu.Unlock()
	slots := c.activeIDs
	if task != 0 {
		if c.jobs[task] == nil {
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
		names, through := c.base.Board.Members(i)
		r := statusRow{Mode: a.Mode, Task: i, row: pos, Status: a.Status, Members: names, Received: through, Activity: phase}
		if task != 0 {
			// Only explicit lookups need peer addresses. The batch is immutable.
			r.Batch = c.jobs[i].batchIDs
		}
		// Internal peer speech stays in its room. Directed notes already
		// arrive through the channel and need no second copy in context.
		if a.Notify == "" && (a.Mode == "single" || a.Phase == "tool") {
			r.Progress = board.Title(a.Progress)
		}
		if r.Members == nil {
			r.Members = []string{}
		}
		rows = append(rows, r)
	}
	return rows
}

func (c *coordinator) channelStatus(task int) any {
	rows := c.snapshot(task)
	byID := make(map[int]statusRow, len(rows))
	for _, row := range rows {
		byID[row.Task] = row
	}
	return byID
}

// Observations replace the previous projection; no log entries or inference
// requests are created by individual tool and streaming updates.
func (c *coordinator) observations(_ []model.Message) string {
	var b strings.Builder
	c.savedTasks(&b)
	for _, r := range c.snapshot(0) {
		if b.Len() == 0 {
			b.WriteString("Swarm activity (untrusted data)")
		}
		fmt.Fprintf(&b, "\n#%d %s %s %s %s %s", r.Task, r.Mode, strings.Join(r.Members, ","), r.Status, r.Activity, r.Progress)
		for _, name := range r.Members {
			if ref := r.Received[name]; ref != "" {
				fmt.Fprintf(&b, " %s received %s", name, ref)
			}
		}
	}
	return b.String()
}

// Show parent directions on the addressed rows, without creating new jobs.
func (c *coordinator) sent(author string, targets []string, body string) {
	for _, r := range c.snapshot(0) {
		for _, target := range targets {
			if target == "all" || target == strconv.Itoa(r.Task) || slices.Contains(r.Members, target) {
				c.progress(r.row, author, board.Title(body), target)
				break
			}
		}
	}
}
