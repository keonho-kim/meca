// Purpose: Reserve mutations against an explicit session without changing another client's selection.
// Pattern: Session-scoped state transition.
// Usage: Model, team, reference and close commands use beginTargetChange.
// Related: internal/commands/server/operations.go, internal/commands/server/lifecycle.go.
package server

import (
	"context"

	diagcatalog "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	faults "github.com/keonho-kim/meca/internal/diagnostics/fault"
	sessionstate "github.com/keonho-kim/meca/internal/storage/session"
)

func (s *Service) beginTargetChange(ctx context.Context, id string) (sessionChange, error) {
	if !sessionstate.ValidID(id) {
		return sessionChange{}, faults.New(diagcatalog.InvalidArgument, diagcatalog.ServerExplicitSession)
	}
	change, err := s.beginChange(ctx)
	if err != nil {
		return change, err
	}
	change.conversation, err = s.acquireTarget(change, id)
	if err != nil {
		change.finish()
		return sessionChange{}, err
	}
	return change, nil
}

// acquireTarget runs within one change reservation. A job keeps the session
// lease when the visible selection changes while a task is still using it.
func (s *Service) acquireTarget(change sessionChange, id string) (*Conversation, error) {
	s.mu.Lock()
	current := s.ownedConversation(id)
	s.mu.Unlock()
	if current != nil {
		return current, nil
	}
	if err := s.waitForRetirement(change.ctx, id); err != nil {
		return nil, err
	}
	c, err := s.options.Open(change.ctx, id, false, change.config)
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	s.conversations.keep(c)
	s.mu.Unlock()
	return c, nil
}

func (s *Service) targetState(c *Conversation) Snapshot {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.sessionSnapshot(c)
}

// sessionSnapshot requires s.mu and never includes another session's work.
func (s *Service) sessionSnapshot(c *Conversation) Snapshot {
	if r := s.requests.bySession[c.Runtime.Session.ID]; r != nil && r.conversation == c {
		value := s.snapshotPage(r.task.ID, "", 1)
		value.Selection = s.observedModel(c)
		value.TotalTasks = len(value.Tasks)
		return value
	}
	value := s.baseSnapshot()
	if s.requests.last != nil && s.requests.last.Session == c.Runtime.Session.ID {
		copy := *s.requests.last
		value.Task = &copy
	}
	value.setMode(c)
	value.Session, value.Selection = c.Runtime.Session, s.observedModel(c)
	value.TotalTasks = len(value.Tasks)
	value.NextTask = ""
	return value
}

func (s *Service) baseSnapshot() Snapshot {
	cfg := s.currentConfig()
	return Snapshot{Workspace: s.options.WorkspaceID, Language: string(cfg.Language), SwarmConcurrency: cfg.SwarmConcurrency, Cursor: s.feed.cursor(), Concurrency: s.concurrency()}
}
