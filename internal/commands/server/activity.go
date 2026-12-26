// Purpose: Track committed drafts, live tools, participants and usage for bounded reconnect snapshots.
// Pattern: Request-owned state projection.
// Usage: emit records state under the service mutex; snapshots copy immutable public values.
// Related: internal/commands/server/projection.go, internal/commands/server/snapshot.go.
package server

import (
	"strings"
	"time"

	"github.com/keonho-kim/meca/internal/agent/record"
	"github.com/keonho-kim/meca/internal/agent/usage"
	"github.com/keonho-kim/meca/internal/agent/work"
)

func (r *request) observe(value record.Event) {
	if value.Statistics != nil && value.Kind == "run_checkpoint" {
		r.final = value.Statistics
	}
	if value.Kind == "progress" || value.Kind == "team_progress" || value.Kind == "tool_started" {
		if draft := r.drafts[value.Agent]; draft != nil {
			draft.Committed = true
			draft.HistorySequence = value.HistorySequence
		}
	}
	if value.TeamEnded() {
		for key := range r.activity {
			if strings.HasPrefix(key, value.Agent+"/") {
				delete(r.activity, key)
			}
		}
	}
	key := ""
	switch value.Kind {
	case "tool_started":
		id := value.CallID
		if value.Call != nil {
			id = value.Call.ExecutionKey()
		}
		key = value.Agent + "/tool/" + id
	case "tool_succeeded", "tool_failed", "tool_interrupted", "tool_skipped":
		id := value.CallID
		if value.Call != nil {
			id = value.Call.ExecutionKey()
		}
		delete(r.activity, value.Agent+"/tool/"+id)
	case "team_notice", "team_work", "progress", "team_progress", "retry", "compaction_started", "compaction_finished":
		key = value.Agent + "/" + value.Kind
	}
	if key == "" {
		return
	}
	if r.activity == nil {
		r.activity = make(map[string]Event)
	}
	if _, exists := r.activity[key]; !exists && len(r.activity) >= 128 {
		return
	}
	value.Text, value.Thinking = clipped(value.Text, 1024), ""
	projected := ProjectEvent(Event{Task: r.task.ID, Session: r.task.Session, Sequence: r.sequence + 1, Record: value})
	if eventBytes(projected) > 8192 {
		if projected.Record.Call != nil {
			call := *projected.Record.Call
			call.Arguments = nil
			projected.Record.Call = &call
		}
		projected.Truncated = true
	}
	r.activity[key] = projected
}

func (r *request) statistics() record.Statistics {
	var s record.Statistics
	if r.final != nil {
		s = *r.final
	} else {
		s = r.meter.Snapshot(false)
	}
	if r.mode == work.Team {
		s.Concurrent = true
	}
	if r.baseline != nil {
		return s.WithSession(*r.baseline)
	}
	return s
}

// Child telemetry carries only aggregate values. Never replay private child events.
func (s *Service) progress(r *request, value record.Event, force bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed || s.requests.active[r.task.ID] != r {
		return
	}
	now := time.Now()
	if !force && now.Sub(r.lastSample) < usage.RefreshInterval {
		return
	}
	r.lastSample = now
	stats := r.statistics()
	value.Statistics = &stats
	s.publish(Event{Task: r.task.ID, Record: value})
}
