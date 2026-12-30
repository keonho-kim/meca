// Purpose: Own detached sessions until their tasks, readers and writer cleanup finish.
// Pattern: Session resource registry with explicit reader leases.
// Usage: Selection, admission and deletion share cancellable retirement and joined cleanup.
// Related: internal/commands/server/lifecycle.go, internal/commands/server/delete.go, internal/commands/server/snapshot.go.
package server

import (
	"context"
	"errors"

	diagcatalog "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	faults "github.com/keonho-kim/meca/internal/diagnostics/fault"
	sessionstate "github.com/keonho-kim/meca/internal/storage/session"
)

func hasKeptCommands(c *Conversation) bool {
	owner, ok := c.Runtime.Tools.(interface{ HasKeptCommands() bool })
	return ok && owner.HasKeptCommands()
}

// idleJobs requires s.mu and detaches entries before cleanup can block.
func (s *Service) idleJobs(keep *Conversation) []*Conversation {
	var values []*Conversation
	for id, c := range s.conversations.jobs {
		if c != keep && c != s.conversations.conversation && s.requests.bySession[id] == nil && !hasKeptCommands(c) {
			delete(s.conversations.jobs, id)
			if s.conversations.retiring == nil {
				s.conversations.retiring = make(map[string]chan struct{})
			}
			s.conversations.retiring[id] = make(chan struct{})
			values = append(values, c)
		}
	}
	if len(s.conversations.jobs) == 0 {
		s.conversations.jobs = nil
	} else if len(values) > len(s.conversations.jobs) {
		remaining := make(map[string]*Conversation, len(s.conversations.jobs))
		for id, c := range s.conversations.jobs {
			remaining[id] = c
		}
		s.conversations.jobs = remaining
	}
	return values
}

// waitForRetirement runs under the caller's change reservation, without s.mu.
// A detached session still owns its writer lease until cleanup completes.
func (s *Service) waitForRetirement(ctx context.Context, id string) error {
	s.mu.Lock()
	done := s.conversations.retiring[id]
	s.mu.Unlock()
	if done == nil {
		return ctx.Err()
	}
	select {
	case <-done:
		return ctx.Err()
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (s *Service) closeReadersAndConversation(c *Conversation) error {
	if c != nil && c.stopReaders != nil {
		c.stopReaders()
	}
	if c != nil {
		c.readers.Wait()
	}
	err := closeConversation(c)
	if c != nil {
		s.mu.Lock()
		id := c.Runtime.Session.ID
		if done := s.conversations.retiring[id]; done != nil {
			delete(s.conversations.retiring, id)
			if len(s.conversations.retiring) == 0 {
				s.conversations.retiring = nil
			}
			close(done)
		}
		s.mu.Unlock()
	}
	return err
}

func closeConversation(c *Conversation) error {
	if c == nil {
		return nil
	}
	c.Model.Close()
	return c.Close()
}

func (s *Service) beginSessionRead(ctx context.Context, id string) (*Conversation, context.Context, func(), error) {
	if !sessionstate.ValidID(id) {
		return nil, nil, nil, faults.New(diagcatalog.InvalidArgument, diagcatalog.ServerExplicitSession)
	}
	s.mu.Lock()
	if s.closed || ctx.Err() != nil {
		s.mu.Unlock()
		return nil, nil, nil, context.Canceled
	}
	c := s.ownedConversation(id)
	if c != nil {
		c, ctx, done, err := s.borrowReadLocked(ctx, c)
		s.mu.Unlock()
		return c, ctx, done, err
	}
	ctx, done := trackLocked(ctx, s.ctx, &s.workers)
	read := s.options.Read
	s.mu.Unlock()
	if read == nil {
		done()
		return nil, nil, nil, faults.New(diagcatalog.NotFound, diagcatalog.ServerConversationIsNotCurrentlyOwned)
	}
	c, err := read(ctx, id)
	if err != nil {
		done()
		return nil, nil, nil, err
	}
	return c, ctx, func() {
		closeErr := closeConversation(c)
		s.mu.Lock()
		s.closeErr = errors.Join(s.closeErr, closeErr)
		s.mu.Unlock()
		done()
	}, nil
}
