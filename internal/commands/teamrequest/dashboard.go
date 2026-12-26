// Purpose: Project the latest redacted child activity for the Swarm dashboard.
// Pattern: Latest snapshot per assignment with change notifications.
// Usage: Single and Team children share the same public event projection.
// Related: internal/commands/teamrequest/assignments.go, internal/serverapi/projection.go.
package teamrequest

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"slices"
	"strconv"
	"strings"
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

// Compare whitespace-insensitive objectives without keeping a second
// normalized copy of each assignment or changing its Markdown.
func objectiveKey(value string) [32]byte {
	h := sha256.New()
	for word := range strings.FieldsSeq(value) {
		h.Write([]byte(word))
		h.Write([]byte{0})
	}
	var sum [32]byte
	h.Sum(sum[:0])
	return sum
}

func (b *batch) publishBatch() {
	c := b.owner
	c.publishing.Lock()
	defer c.publishing.Unlock()
	s := c.service
	s.mu.Lock()
	rows := s.assignments
	if len(c.jobs) == 0 {
		rows = nil
	}
	update := work.AssignmentUpdate{Replace: len(rows) == 0}
	if c.base.AssignmentsChanged != nil {
		update.Rows = make([]work.Assignment, 0, len(b.Tasks))
	}
	batchID := rand.Text()
	now := time.Now()
	at := now.Format("15:04:05")
	for i := range b.Tasks {
		t := &b.Tasks[i]
		if t.id != 0 && b.resume {
			c.saved = slices.DeleteFunc(c.saved, func(prior work.Task) bool { return prior.ID == t.id })
		}
		if t.slot < 0 {
			t.slot = len(rows)
			title := c.base.Vault.Redact(t.Objective)
			rows = append(rows, work.Assignment{Slot: uint32(t.slot + 1), ID: batchID + "-" + strconv.Itoa(t.slot+1), Time: at, Mode: t.Mode, Title: title})
			c.jobs = append(c.jobs, job{session: t.Session, objective: title, key: t.key, mode: t.Mode})
		}
		j := &c.jobs[t.slot]
		j.id = t.id
		if t.id > 0 {
			rows[t.slot].ID = work.TaskKey(t.id)
		}
		j.stopping = false
		if j.key != t.key || j.objective != t.Objective {
			j.key, j.objective = t.key, c.base.Vault.Redact(t.Objective)
			rows[t.slot].Title = j.objective
		}
		if t.From > 0 {
			// Another batch can retry the source while this task waits for a lease.
			prior := c.jobs[t.From-1].report
			t.input = &prior
		}
		j.task = *t
		j.directory = t.Directory
		j.status = "queued"
		j.predecessor = -1
		if pos := max(t.After, t.AfterReport); pos > 0 {
			j.predecessor = b.Tasks[pos-1].slot
			if t.AfterReport > 0 {
				source := &c.jobs[j.predecessor].task
				source.recipients = append(source.recipients, t.slot+1)
			}
		}
		c.activeSlots = append(c.activeSlots, t.slot)
		row := &rows[t.slot]
		row.SourceTask = uint32(t.From)
		row.Revision++
		row.Attempt = max(row.Attempt, uint32(t.attempt)) + 1
		row.QueuedMillis = c.base.Meter.ElapsedMillis(now)
		row.LaunchedMillis, row.FinishedMillis = nil, nil
		row.Recipients, row.ChangedFiles = 0, 0
		if c.base.Board.Shared() {
			c.base.Board.Group.QueueSaved(t.slot+1, t.id)
		}
		row.Updated = at
		row.Author, row.Notify = "", ""
		row.Status, row.Phase, row.Tool, row.Progress = "queued", "", "", ""
		if j.predecessor >= 0 {
			row.Phase = "dependency"
		}
		if update.Rows != nil {
			update.Rows = append(update.Rows, *row)
		}
	}
	slices.Sort(c.activeSlots)
	s.assignments = rows
	s.mu.Unlock()
	if send := b.owner.base.AssignmentsChanged; send != nil {
		send(update)
	}
}

func (c *coordinator) phase(i int, phase, tool, progress string) {
	// Serialize notices without holding the service lock across callbacks.
	c.publishing.Lock()
	defer c.publishing.Unlock()
	c.publishPhase(i, phase, tool, progress, "", "", nil)
}

func (c *coordinator) progress(i int, author, title, notify string) {
	c.publishing.Lock()
	defer c.publishing.Unlock()
	c.publishPhase(i, "progress", "", title, author, notify, nil)
}

func (c *coordinator) publishPhase(i int, phase, tool, progress, author, notify string, result *report) {
	if phase == "model" || phase == "receiving" {
		if c.receiving == nil {
			c.receiving = make(map[int]time.Time)
		}
		c.receiving[i] = time.Now()
	} else if phase != "progress" {
		delete(c.receiving, i)
	}
	s := c.service
	s.mu.Lock()
	row := &s.assignments[i]
	previous := *row
	switch phase {
	case "completed", "blocked", "failed", "cancelled", "suspended", "running":
		row.Status = phase
		elapsed := c.base.Meter.ElapsedMillis(time.Now())
		if result != nil {
			row.FinishedMillis = &elapsed
			row.Recipients, row.ChangedFiles = uint32(len(result.Received)), uint32(len(result.Paths))
		} else if row.LaunchedMillis == nil {
			row.LaunchedMillis = &elapsed
		}
		if progress != "" {
			row.Author, row.Notify = "", ""
			row.Progress = progress
		}
		row.Phase, row.Tool = "", ""
	case "progress":
		row.Author, row.Notify, row.Progress = author, notify, progress
	default:
		row.Phase, row.Tool = phase, tool
	}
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
