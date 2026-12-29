// Purpose: Admit bounded independent tasks and locate their session-owned runtime state.
// Pattern: Event-owner registry with serialized preparation and explicit capacity checks.
// Usage: Start reserves admission; controls and snapshots look up active task identities.
// Related: internal/commands/server/tasks.go, internal/commands/server/operations.go, internal/commands/server/execution.go.
package server

import (
	"context"

	diagcatalog "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	faults "github.com/keonho-kim/meca/internal/diagnostics/fault"
)

func (s *Service) concurrency() int { return max(1, s.options.Concurrency) }

// ownedConversation requires s.mu; presentation selection does not own a task's session.
func (s *Service) ownedConversation(id string) *Conversation {
	if c := s.conversations.conversation; c != nil && c.Runtime.Session.ID == id {
		return c
	}
	return s.conversations.jobs[id]
}

// displayRequest requires s.mu; selecting another conversation never changes task ownership.
func (s *Service) displayRequest() *request {
	if s.conversations.conversation != nil {
		if r := s.requests.bySession[s.conversations.conversation.Runtime.Session.ID]; r != nil {
			return r
		}
	}
	var selected *request
	for _, r := range s.requests.active {
		if selected == nil || r.task.ID < selected.task.ID {
			selected = r
		}
	}
	return selected
}

func (s *Service) sessionIdle(c *Conversation) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if c != nil && s.requests.bySession[c.Runtime.Session.ID] != nil {
		return faults.New(diagcatalog.Conflict, diagcatalog.ServerSessionTaskActive)
	}
	return nil
}

func (s *Service) beginAdmission(ctx context.Context) (sessionChange, error) {
	s.mu.Lock()
	if s.requests.admissions == nil {
		s.requests.admissions = make(chan struct{}, 1)
	}
	gate := s.requests.admissions
	s.mu.Unlock()
	select {
	case gate <- struct{}{}:
	case <-ctx.Done():
		return sessionChange{}, ctx.Err()
	case <-s.ctx.Done():
		return sessionChange{}, s.ctx.Err()
	}
	change, err := s.reserveChange(ctx, gate)
	if err != nil {
		<-gate
	}
	return change, err
}
