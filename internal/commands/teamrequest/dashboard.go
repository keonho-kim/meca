// Purpose: Project the latest redacted child activity for the Swarm dashboard.
// Pattern: Latest snapshot per assignment with change notifications.
// Usage: Single and Team children share the same public event projection.
// Related: internal/commands/teamrequest/assignments.go, internal/serverapi/projection.go.
package teamrequest

import (
	"context"
	"crypto/sha256"
	"slices"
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

// Index a short digest prefix. Always verify the full key and scope so
// collisions and identical objectives in disjoint directories stay independent.
func bucket(key [32]byte) [8]byte { return [8]byte(key[:]) }

func (c *coordinator) register(j *job, t *assignment, title string) {
	if j.resumable {
		c.retries--
	}
	old, key := bucket(j.key), bucket(t.key)
	if j.task != 0 && old != key {
		head := c.byObjective[old]
		for link := &head; *link != nil; link = &(*link).same {
			if *link == j {
				*link = j.same
				break
			}
		}
		if head == nil {
			delete(c.byObjective, old)
		} else {
			c.byObjective[old] = head
		}
	}
	if j.task == 0 || old != key {
		j.same = c.byObjective[key]
		c.byObjective[key] = j
	}
	*j = job{handoff: handoff{task: t.id, status: "queued", objective: title}, row: j.row, started: t.Session != "", mode: t.Mode, key: t.key, same: j.same, directory: t.Directory, shared: t.shared}
}

func (b *batch) publishBatch() {
	c := b.owner
	c.publishing.Lock()
	defer c.publishing.Unlock()
	s := c.service
	s.mu.Lock()
	rows := s.assignments
	first := c.jobs == nil
	if first {
		c.jobs = make(map[int]*job, len(b.Tasks))
		c.byObjective = make(map[[8]byte]*job, len(b.Tasks))
		if !b.resume {
			rows = nil
		}
	}
	update := work.AssignmentUpdate{Replace: first}
	if !first && c.base.AssignmentsChanged != nil {
		update.Rows = make([]work.Assignment, 0, len(b.Tasks))
	}
	now := time.Now()
	at := now.Format("15:04:05")
	// One immutable list shared by the queued jobs. No other child's
	// objective, private session or history is exposed.
	var ids []int
	if c.base.Board.Shared() && !b.resume && len(b.Tasks) > 1 {
		ids = make([]int, len(b.Tasks))
	}
	for i := range b.Tasks {
		t := &b.Tasks[i]
		if t.id == 0 { // Non-persistent executors still assign a stable number per task.
			t.id = c.maxID + 1
		}
		c.maxID = max(c.maxID, t.id)
		j := c.jobs[t.id]
		if j == nil {
			id := work.TaskKey(t.id)
			pos := -1
			if b.resume {
				pos = slices.IndexFunc(rows, func(row work.Assignment) bool { return row.ID == id })
			}
			if pos < 0 {
				pos = len(rows)
				rows = append(rows, work.Assignment{Slot: uint32(pos + 1), ID: id, Mode: t.Mode})
			}
			j = &job{row: pos}
			c.jobs[t.id] = j
		}
		title := c.base.Vault.Redact(t.Objective)
		c.register(j, t, title)
		if t.From > 0 && !b.resume {
			// Another batch can retry the source while this task waits for a lease.
			prior := c.jobs[t.From].handoff
			t.input = &prior
		}
		row := &rows[j.row]
		if c.reader == nil {
			t.attempt = int(row.Attempt)
		}
		if ids != nil {
			ids[i] = t.id
			t.batchIDs = ids
		}
		j.queued = new(*t)
		if pos := max(t.After, t.AfterReport); pos > 0 {
			j.predecessor = b.Tasks[pos-1].id
			if t.AfterReport > 0 {
				source := c.jobs[j.predecessor].queued
				source.recipients = append(source.recipients, t.id)
			}
		}
		c.activeIDs = append(c.activeIDs, t.id)
		row.Title, row.Time = title, at
		row.SourceTask = uint32(t.From)
		row.Revision++
		row.Attempt = uint32(t.attempt)
		row.QueuedMillis = c.base.Meter.ElapsedMillis(now)
		row.LaunchedMillis, row.FinishedMillis = nil, nil
		row.Recipients, row.ChangedFiles = 0, 0
		if c.base.Board.Shared() {
			c.base.Board.Group.Queue(t.id)
		}
		row.Updated = at
		row.Author, row.Notify = "", ""
		row.Status, row.Phase, row.Tool, row.Progress = "queued", "", "", ""
		if j.predecessor > 0 {
			row.Phase = "dependency"
		}
		if update.Rows != nil {
			update.Rows = append(update.Rows, *row)
		}
	}
	if b.resume {
		c.saved = slices.DeleteFunc(c.saved, func(t work.Task) bool { return c.jobs[t.ID] != nil })
	}
	slices.Sort(c.activeIDs)
	s.assignments = rows
	if first && c.base.AssignmentsChanged != nil {
		update.Rows = slices.Clone(rows)
	}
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
			// Queueing or restoring a blocked dependency is not another attempt.
			row.Attempt++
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
