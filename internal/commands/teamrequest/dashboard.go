// Purpose: Project the latest redacted child activity for the Swarm dashboard.
// Pattern: Latest snapshot per assignment with change notifications.
// Usage: Single and Team children share the same public event projection.
// Related: internal/commands/teamrequest/assignments.go, internal/serverapi/projection.go.
package teamrequest

import (
	"context"
	"slices"
	"time"

	"github.com/keonho-kim/meca/internal/agent/work"
)

func (s *Service) RestoreBoard(ctx context.Context) error {
	source, ok := s.Repository.(interface {
		SavedAssignments(context.Context) ([]work.Assignment, error)
	})
	if !ok {
		return nil
	}
	rows, err := source.SavedAssignments(ctx)
	if err == nil {
		s.mu.Lock()
		s.assignments = rows
		s.mu.Unlock()
	}
	return err
}

func (s *Service) ClearAssignments() {
	s.mu.Lock()
	s.assignments = nil
	s.mu.Unlock()
}

func (s *Service) Assignments() []work.Assignment {
	if s == nil {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.assignments)
}

// The scheduler owns jobs. The dashboard owns stable row locations and
// revisions. Never hold the service mutex across a presentation callback.
func (b *batch) publishBatch() {
	c := b.owner
	c.publishing.Lock()
	defer c.publishing.Unlock()
	first := b.registerJobs()
	s := c.service
	s.mu.Lock()
	rows := s.assignments
	if first && !b.resume {
		rows = nil
	}
	update := work.AssignmentUpdate{Replace: first}
	if !first && c.base.AssignmentsChanged != nil {
		update.Rows = make([]work.Assignment, 0, len(b.Tasks))
	}
	now := time.Now()
	at := now.Format("15:04:05")
	queued := c.base.Meter.ElapsedMillis(now)
	for i := range b.Tasks {
		t := &b.Tasks[i]
		j := c.jobs[t.id]
		if j.row < 0 {
			key := work.TaskKey(t.id)
			if b.resume {
				j.row = slices.IndexFunc(rows, func(row work.Assignment) bool { return row.ID == key })
			}
			if j.row < 0 {
				j.row = len(rows)
				rows = append(rows, work.Assignment{Slot: uint32(j.row + 1), ID: key})
			}
		}
		row := &rows[j.row]
		if c.reader == nil {
			t.attempt = int(row.Attempt)
			j.queued.attempt = t.attempt
		}
		*row = work.Assignment{
			ID: row.ID, Slot: row.Slot, Revision: row.Revision + 1, Mode: t.Mode,
			Title: j.objective, Time: at, Updated: at, SourceTask: uint32(t.From),
			Attempt: uint32(t.attempt), QueuedMillis: queued, Status: work.Queued,
		}
		if j.predecessor > 0 {
			row.Phase = "dependency"
		}
		if update.Rows != nil {
			update.Rows = append(update.Rows, *row)
		}
	}
	s.assignments = rows
	if first && c.base.AssignmentsChanged != nil {
		update.Rows = slices.Clone(rows)
	}
	s.mu.Unlock()
	if send := c.base.AssignmentsChanged; send != nil {
		send(update)
	}
}

func (c *coordinator) publishLaunch(i int) {
	c.publishing.Lock()
	defer c.publishing.Unlock()
	c.updateRow(i, func(row *work.Assignment) {
		row.Status = work.Running
		row.Phase, row.Tool = "", ""
		row.Attempt++
		row.LaunchedMillis = new(c.base.Meter.ElapsedMillis(time.Now()))
	})
}

func (c *coordinator) publishResult(i int, r report) {
	detail := r.Warning
	if r.Failure != nil {
		detail = r.Failure.Code + " · " + r.Failure.Message
	}
	if r.Status == work.Blocked {
		detail = r.Report
	}
	c.publishing.Lock()
	defer c.publishing.Unlock()
	delete(c.receiving, i)
	c.updateRow(i, func(row *work.Assignment) {
		row.Status = r.Status
		row.Phase, row.Tool = "", ""
		row.FinishedMillis = new(c.base.Meter.ElapsedMillis(time.Now()))
		row.Recipients, row.ChangedFiles = uint32(len(r.Received)), uint32(len(r.Paths))
		if detail != "" {
			row.Author, row.Notify, row.Progress = "", "", detail
		}
	})
}

func (c *coordinator) phase(i int, phase, tool string) {
	c.publishing.Lock()
	defer c.publishing.Unlock()
	c.publishPhase(i, phase, tool)
}

// A transient observation never changes the assignment lifetime or author.
func (c *coordinator) publishPhase(i int, phase, tool string) {
	c.updateRow(i, func(row *work.Assignment) {
		if row.FinishedMillis != nil {
			return
		}
		if phase == "model" || phase == "receiving" {
			if c.receiving == nil {
				c.receiving = make(map[int]time.Time)
			}
			c.receiving[i] = time.Now()
		} else {
			delete(c.receiving, i)
		}
		row.Phase, row.Tool = phase, tool
	})
}

func (c *coordinator) progress(i int, author, title, notify string) {
	c.publishing.Lock()
	defer c.publishing.Unlock()
	c.updateRow(i, func(row *work.Assignment) {
		row.Author, row.Notify, row.Progress = author, notify, title
	})
}

// The caller holds publishing to serialize changes with their notifications.
func (c *coordinator) updateRow(i int, apply func(*work.Assignment)) {
	s := c.service
	s.mu.Lock()
	row := &s.assignments[i]
	previous := *row
	apply(row)
	if previous == *row {
		s.mu.Unlock()
		return
	}
	row.Revision++
	row.Updated = time.Now().Format("15:04:05")
	updated := *row
	// Only admission and retry carry the full current objective.
	updated.Title = ""
	s.mu.Unlock()
	if send := c.base.AssignmentsChanged; send != nil {
		send(work.AssignmentUpdate{Rows: []work.Assignment{updated}})
	}
}
