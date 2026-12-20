// Purpose: Project the latest redacted child activity for the Swarm dashboard.
// Pattern: Latest snapshot per assignment with change notifications.
// Usage: Single and Team children share the same public event projection.
// Related: internal/commands/teamrequest/assignments.go, internal/serverapi/projection.go.
package teamrequest

import (
	"crypto/rand"
	"crypto/sha256"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/keonho-kim/meca/internal/agent/work"
)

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
	batchID := rand.Text()
	at := time.Now().Format("15:04:05")
	for i := range b.Tasks {
		t := &b.Tasks[i]
		if t.slot < 0 {
			t.slot = len(rows)
			title := c.base.Vault.Redact(t.Objective)
			rows = append(rows, work.Assignment{ID: batchID + "-" + strconv.Itoa(t.slot+1), Time: at, Mode: t.Mode, Title: title})
			c.jobs = append(c.jobs, job{session: t.Session, objective: title, key: t.key, mode: t.Mode})
		}
		j := &c.jobs[t.slot]
		j.task = *t
		j.directory = t.Directory
		j.status = "queued"
		j.predecessor = -1
		if t.After > 0 {
			j.predecessor = b.Tasks[t.After-1].slot
		}
		c.pending++
		row := &rows[t.slot]
		if t.From != 0 {
			row.SourceTask = uint32(t.From)
		}
		row.Revision++
		row.Attempt++
		row.Updated = at
		row.Author, row.Notify = "", ""
		row.Status, row.Phase, row.Tool, row.Progress = "queued", "", "", ""
		if t.After > 0 {
			row.Phase = "dependency"
		}
	}
	s.assignments = rows
	s.mu.Unlock()
	if send := b.owner.base.AssignmentsChanged; send != nil {
		send(work.AssignmentUpdate{Replace: true, Rows: slices.Clone(rows)})
	}
}

func (c *coordinator) phase(i int, phase, tool, progress string) {
	// Serialize notices without holding the service lock across callbacks.
	c.publishing.Lock()
	defer c.publishing.Unlock()
	c.publishPhase(i, phase, tool, progress, "", "")
}

func (c *coordinator) progress(i int, author, title, notify string) {
	c.publishing.Lock()
	defer c.publishing.Unlock()
	c.publishPhase(i, "progress", "", title, author, notify)
}

func (c *coordinator) publishPhase(i int, phase, tool, progress, author, notify string) {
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
	case "completed", "blocked", "failed", "cancelled", "running":
		row.Status = phase
		if progress != "" {
			row.Notify = ""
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
	// The immutable parent objective travels once per batch or full snapshot.
	updated.Title = ""
	s.mu.Unlock()
	if send := c.base.AssignmentsChanged; send != nil {
		send(work.AssignmentUpdate{Rows: []work.Assignment{updated}})
	}
}
