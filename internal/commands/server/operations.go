// Purpose: Reserve idle state changes and join cancellable I/O without holding the state mutex.
// Pattern: Explicit operation ownership and state reservation.
// Usage: Session, model, admission and read use cases hold a reservation or reader until cleanup finishes.
// Related: internal/commands/server/service.go, internal/commands/server/lifecycle.go.
package server

import (
	"context"
	"errors"

	"github.com/keonho-kim/meca/internal/config"
	diagcatalog "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	faults "github.com/keonho-kim/meca/internal/diagnostics/fault"
)

type sessionChange struct {
	ctx          context.Context
	conversation *Conversation
	config       config.Config
	finish       func()
}

// trackLocked requires s.mu; Close cannot begin waiting before registration.
func (s *Service) trackLocked(ctx context.Context) (context.Context, func()) {
	s.workers.Add(1)
	ctx, cancel := context.WithCancel(ctx)
	stop := context.AfterFunc(s.ctx, cancel)
	return ctx, func() { stop(); cancel(); s.workers.Done() }
}

func (s *Service) beginOperation(ctx context.Context) (context.Context, func(), error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return nil, nil, err
	}
	if s.closed || s.ctx.Err() != nil {
		return nil, nil, faults.New(diagcatalog.Unavailable, diagcatalog.ServerServerIsShuttingDown)
	}
	ctx, done := s.trackLocked(ctx)
	return ctx, done, nil
}

func (s *Service) beginChange(ctx context.Context) (sessionChange, error) {
	return s.reserveChange(ctx, nil)
}

// Task admission additionally owns a queue slot. Transfer it together with
// the change reservation so every error path releases both.
func (s *Service) reserveChange(ctx context.Context, gate chan struct{}) (sessionChange, error) {

	s.mu.Lock()
	defer s.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return sessionChange{}, err
	}
	if err := s.requireAvailable(); err != nil {
		return sessionChange{}, err
	}
	if gate != nil && len(s.requests.active) >= s.concurrency() {
		return sessionChange{}, faults.New(diagcatalog.ResourceExhausted, diagcatalog.ServerTaskCapacity)
	}
	s.changing = true
	ctx, done := s.trackLocked(ctx)
	return sessionChange{ctx: ctx, conversation: s.conversations.conversation, config: s.currentConfig(), finish: func() {
		s.endChange()
		if gate != nil {
			<-gate
		}
		done()
	}}, nil
}

// endChange keeps session preparation resources alive until the reservation ends.
func (s *Service) endChange() {
	s.mu.Lock()
	var keep *Conversation
	if s.requests.last != nil {
		keep = s.conversations.jobs[s.requests.last.Session]
	}
	retired := s.idleJobs(keep)
	s.mu.Unlock()
	var closeErr error
	for _, c := range retired {
		closeErr = errors.Join(closeErr, s.closeReadersAndConversation(c))
	}
	s.mu.Lock()
	s.closeErr = errors.Join(s.closeErr, closeErr)
	s.changing, s.requests.admitting = false, ""
	s.feed.wake()
	s.mu.Unlock()
}

func (s *Service) beginRead(ctx context.Context) (*Conversation, context.Context, func(), error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return nil, nil, nil, err
	}
	if err := s.requireConversation(); err != nil {
		return nil, nil, nil, err
	}
	if s.changing {
		return nil, nil, nil, faults.New(diagcatalog.Conflict, diagcatalog.ServerSessionConfigurationIsChanging)
	}
	return s.borrowReadLocked(ctx, s.conversations.conversation)
}

// borrowReadLocked registers the reader before a close can start waiting.
func (s *Service) borrowReadLocked(ctx context.Context, c *Conversation) (*Conversation, context.Context, func(), error) {
	if c.readContext == nil {
		c.readContext, c.stopReaders = context.WithCancel(s.ctx)
	}
	c.readers.Add(1)
	ctx, cancel := context.WithCancel(ctx)
	stop := context.AfterFunc(c.readContext, cancel)
	return c, ctx, func() { stop(); cancel(); c.readers.Done() }, nil
}
