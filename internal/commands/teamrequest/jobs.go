// Purpose: Index admitted assignments and bind immutable inputs, retries and dependencies.
// Pattern: Request-local job registry guarded by the coordinator lock.
// Usage: Admission of a batch registers jobs before dashboard publication or scheduling.
// Related: internal/commands/teamrequest/delegation.go, internal/commands/teamrequest/schedule.go.
package teamrequest

import (
	"context"
	"crypto/sha256"
	"fmt"
	"slices"
	"strings"

	"github.com/keonho-kim/meca/internal/agent/team/contribution"
	"github.com/keonho-kim/meca/internal/agent/work"
)

type job struct {
	handoff
	mode, directory           string
	row, predecessor          int
	stopping, shared, started bool
	key                       [32]byte
	same                      *job
	batchIDs                  []int
	queued                    *assignment
	cancel                    context.CancelCauseFunc
}

func (j *job) active() bool { return work.ActiveAssignment(j.status) }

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
	*j = job{handoff: handoff{task: t.id, status: work.Queued, objective: title}, row: j.row, started: t.Session != "", mode: t.Mode, key: t.key, same: j.same, directory: t.Directory, shared: t.shared}
}

// Identical instructions in disjoint workspaces are independent.
func (t *assignment) matches(key [32]byte, directory string) bool {
	return t.key == key && (t.Directory == "" || directory == "" || contribution.Overlaps(t.Directory, directory))
}

// Overlap is temporary. Let the normal completion queue wake the next
// owner. Only explicit after dependencies propagate a predecessor failure.
func (c *coordinator) resolveRetry(t *assignment, add func(string, string, string)) {
	for old := c.byObjective[bucket(t.key)]; old != nil; old = old.same {
		id := old.task
		same := t.matches(old.key, old.directory)
		if same && (t.From != id || old.mode == t.Mode) {
			if old.active() || c.reader != nil || old.started || old.mode != t.Mode {
				add("objective", "distinct work or use resume", fmt.Sprintf("already assigned on board as task %d", id))
				return
			}
			t.id = id
		}
	}
}

// registerJobs snapshots the previous handoff before a retry can change it.
// A shared batch exposes only task numbers, never another worker's objective.
func (b *batch) registerJobs() bool {
	c := b.owner
	first := c.jobs == nil
	if first {
		c.jobs = make(map[int]*job, len(b.Tasks))
		c.byObjective = make(map[[8]byte]*job, len(b.Tasks))
	}
	var ids []int
	if c.base.Board.Shared() && !b.resume && len(b.Tasks) > 1 {
		ids = make([]int, len(b.Tasks))
	}
	for i := range b.Tasks {
		t := &b.Tasks[i]
		if t.id == 0 {
			t.id = c.maxID + 1
		}
		c.maxID = max(c.maxID, t.id)
		j := c.jobs[t.id]
		if j == nil {
			j = &job{row: -1}
			c.jobs[t.id] = j
		}
		c.register(j, t, c.base.Vault.Redact(t.Objective))
		if t.From > 0 && !b.resume {
			t.inputs = append(t.inputs, c.jobs[t.From].handoff)
		}
		if ids != nil {
			ids[i] = t.id
			j.batchIDs = ids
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
		if c.base.Board.Shared() {
			c.base.Board.Group.Queue(t.id)
		}
	}
	if b.resume {
		c.saved = slices.DeleteFunc(c.saved, func(t work.Task) bool { return c.jobs[t.ID] != nil })
	}
	slices.Sort(c.activeIDs)
	return first
}
