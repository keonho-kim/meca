// Purpose: Reserve idle state changes and join cancellable I/O without holding the state mutex.
// Pattern: Explicit operation ownership and state reservation.
// Usage: Session, model, admission and read use cases hold a reservation or reader until cleanup finishes.
// Related: internal/commands/server/service.go, internal/commands/server/lifecycle.go.
package server

import (
	"context"
	"errors"
	"sync"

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

// Start the reference before releasing the owner's lock. Shutdown joins
// both request cancellation and loss of the enclosing conversation.
func trackLocked(ctx, owner context.Context, users *sync.WaitGroup) (context.Context, func()) {
	users.Add(1)
	ctx, cancel := context.WithCancel(ctx)
	stop := context.AfterFunc(owner, cancel)
	return ctx, func() { stop(); cancel(); users.Done() }
}

func (s *Service) checkOpenLocked() error {
	if s.closed || s.ctx.Err() != nil {
		return faults.New(diagcatalog.Unavailable, diagcatalog.ServerServerIsShuttingDown)
	}
	return nil
}

func (s *Service) beginOperation(ctx context.Context) (context.Context, func(), error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return nil, nil, err
	}
	if err := s.checkOpenLocked(); err != nil {
		return nil, nil, err
	}
	ctx, done := trackLocked(ctx, s.ctx, &s.workers)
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
	if err := s.checkOpenLocked(); err != nil {
		return sessionChange{}, err
	}
	if s.completionErr != nil {
		return sessionChange{}, faults.New(diagcatalog.CompletionNotSaved, diagcatalog.CompletionUncertain)
	}
	if s.executionErr != nil {
		return sessionChange{}, faults.New(diagcatalog.Internal, diagcatalog.UnexpectedFailure)
	}
	if s.changing {
		return sessionChange{}, faults.New(diagcatalog.Conflict, diagcatalog.ServerSessionConfigurationIsChanging)
	}

	if gate != nil && len(s.requests.active) >= s.concurrency() {
		return sessionChange{}, faults.New(diagcatalog.ResourceExhausted, diagcatalog.ServerTaskCapacity)
	}
	s.changing = true
	ctx, done := trackLocked(ctx, s.ctx, &s.workers)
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
	if err := s.checkOpenLocked(); err != nil {
		return nil, nil, nil, err
	}
	if s.conversations.conversation == nil {
		return nil, nil, nil, faults.New(diagcatalog.FailedPrecondition, diagcatalog.ServerOpenASessionFirst)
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
	child, done := trackLocked(ctx, c.readContext, &c.readers)
	return c, child, done, nil
}
