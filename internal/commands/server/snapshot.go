// Purpose: Expose current state and visible history without retaining a read lock during storage I/O.
// Pattern: Server read use cases.
// Usage: State and reconnects use snapshots; clients page durable history and requested originals.
// Related: internal/commands/server/events.go, internal/storage/sqlite/timeline.go.
package server

import (
	"context"
	"sort"

	"github.com/keonho-kim/meca/internal/agent/work"
	diagcatalog "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	faults "github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/runtime/receipt"
	"github.com/keonho-kim/meca/internal/storage/history"
	sessionstate "github.com/keonho-kim/meca/internal/storage/session"
	"github.com/keonho-kim/meca/internal/textlimit"
)

func (s *Service) State() Snapshot {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.snapshot()
}

func (s *Service) snapshot() Snapshot { return s.snapshotPage("", "", 32) }

func (r *request) executionState() ExecutionState {
	c := r.conversation
	return ExecutionState{Task: r.task.ID, Session: c.Runtime.Session, Selection: c.Runtime.Selection, Team: r.mode == work.Team, StartedAt: r.started, Statistics: r.statistics()}
}

func (s *Service) snapshotPage(taskID, after string, limit int) Snapshot {
	value := s.baseSnapshot()
	selected := s.requests.active[taskID]
	if taskID == "" {
		selected = s.displayRequest()
	}
	var ids []string
	if taskID != "" {
		if r := s.requests.active[taskID]; r != nil && taskID > after {
			ids = []string{taskID}
		}
	} else {
		ids = make([]string, 0, len(s.requests.active))
		for id := range s.requests.active {
			if id > after {
				ids = append(ids, id)
			}
		}
		sort.Strings(ids)
	}
	value.TotalTasks = len(s.requests.active)
	if len(ids) > limit {
		value.NextTask = ids[limit-1]
		ids = ids[:limit]
	}
	if len(ids) > 0 {
		value.Tasks = make([]receipt.Task, 0, len(ids))
		value.Executions = make([]ExecutionState, 0, len(ids))
	}
	draftBudget, activityBudget := 512<<10, 256<<10
	for _, id := range ids {
		r := s.requests.active[id]
		value.Tasks = append(value.Tasks, r.task)
		if r.conversation != nil {
			value.Executions = append(value.Executions, r.executionState())
			if r == selected {
				value.Execution = &value.Executions[len(value.Executions)-1]
			}
		}
		for _, draft := range r.drafts {
			d := draft.Draft
			d.Task = r.task.ID
			d.TextBytes, d.ThinkingBytes = int64(draft.textBytes), int64(draft.thinkingBytes)
			d.Text, d.Thinking = textlimit.Prefix(d.Text, min(draftPreviewBytes, draftBudget)), textlimit.Prefix(d.Thinking, min(draftPreviewBytes, max(0, draftBudget-len(d.Text))))
			draftBudget -= len(d.Text) + len(d.Thinking)
			d.Truncated = d.Truncated || int64(len(d.Text)) < d.TextBytes || int64(len(d.Thinking)) < d.ThinkingBytes
			value.Drafts = append(value.Drafts, d)
		}
		for _, activity := range r.activity {
			activity.Workspace = s.options.WorkspaceID
			if size := eventBytes(activity); size <= activityBudget {
				value.Activity = append(value.Activity, activity)
				activityBudget -= size
			} else {
				value.ActivityTruncated = true
			}
		}
	}
	// IDs are already ordered before paging.
	if taskID == "" {
		if c := s.conversations.conversation; c != nil {
			value.setMode(c)
			value.Session, value.Selection = c.Runtime.Session, s.observedModel(c)
		}
	} else if selected != nil && selected.conversation != nil {
		c := selected.conversation
		value.setMode(c)
		value.Session, value.Selection = c.Runtime.Session, c.Runtime.Selection
	}
	if selected != nil {
		task := selected.task
		value.Task = &task
		if selected.conversation != nil && value.Execution == nil {
			state := selected.executionState()
			value.Execution = &state
		}
	} else if last := s.requests.last; last != nil && (taskID == "" || last.ID == taskID) {
		task := *last
		value.Task = &task
	}
	sort.Slice(value.Drafts, func(i, j int) bool {
		if value.Drafts[i].Task != value.Drafts[j].Task {
			return value.Drafts[i].Task < value.Drafts[j].Task
		}
		return value.Drafts[i].StartSequence < value.Drafts[j].StartSequence
	})
	sort.Slice(value.Activity, func(i, j int) bool {
		if value.Activity[i].Task != value.Activity[j].Task {
			return value.Activity[i].Task < value.Activity[j].Task
		}
		return value.Activity[i].Sequence < value.Activity[j].Sequence
	})
	return value
}

func (s *Service) History(ctx context.Context, session string, before int64, limit int) ([]history.Record, int64, error) {
	if before < 0 || limit < 1 || limit > 100 || session != "" && !sessionstate.ValidID(session) {
		return nil, 0, faults.New(diagcatalog.InvalidArgument, diagcatalog.ServerHistoryLimitMustBeToAndCursor)
	}
	var c *Conversation
	var done func()
	var err error
	if session != "" {
		c, ctx, done, err = s.beginSessionRead(ctx, session)
	} else {
		c, ctx, done, err = s.beginRead(ctx)
	}
	if err != nil {
		return nil, 0, err
	}
	defer done()
	return c.History.TimelineSummaries(ctx, c.Runtime.Session.ID, before, limit, history.ReadBounds{MaxBytes: MaxReadBytes, TextBytes: 16 << 10})
}
