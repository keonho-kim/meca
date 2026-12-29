// Purpose: Admit durable requests and own their lifetime independently of client connections.
// Pattern: Explicit request state transitions.
// Usage: Start, TaskStatus and Cancel are shared by every server transport.
// Related: internal/commands/server/controls.go, internal/storage/serverrequests/ledger.go.
package server

import (
	"context"
	"errors"
	"sync"
	"time"

	modelapi "github.com/keonho-kim/meca/internal/agent/model"
	"github.com/keonho-kim/meca/internal/agent/record"
	"github.com/keonho-kim/meca/internal/agent/usage"
	"github.com/keonho-kim/meca/internal/agent/work"
	conversationruntime "github.com/keonho-kim/meca/internal/commands/conversation"
	"github.com/keonho-kim/meca/internal/commands/input"
	diagcatalog "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	faults "github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/host"
)

type request struct {
	mode            work.Mode
	compactOnly     bool
	releaseCapacity func()
	draftCleanup    error
	draftGeneration uint64
	started         time.Time
	activity        map[string]Event
	meter           *usage.Request
	baseline        *modelapi.TokenUsage
	final           *record.Statistics
	lastSample      time.Time
	outputMu        sync.Mutex
	originals       map[string]*draftOriginal
	sequence        uint64
	model           *conversationruntime.Model
	conversation    *Conversation
	task            Task
	cancel          context.CancelFunc
	steering        []string
	steeringBytes   int
	steeringReady   chan struct{}
	drafts          map[string]*draftState
}

func (s *Service) admitTask(ctx context.Context, session, key string, identity [32]byte, request input.Request) (Task, error) {
	change, err := s.beginAdmission(ctx)
	if err != nil {
		return s.reconcileAdmission(ctx, session, key, identity, err)
	}
	defer change.finish()
	s.mu.Lock()
	c := s.ownedConversation(session)
	s.mu.Unlock()
	change.conversation = c
	if c == nil {
		if err := s.waitForRetirement(change.ctx, session); err != nil {
			return Task{}, err
		}
		c, err = s.options.Open(change.ctx, session, false, change.config)
		if err != nil {
			return Task{}, err
		}
		change.conversation = c
		s.mu.Lock()
		s.conversations.jobs[session] = c
		s.mu.Unlock()
	}
	if err := s.sessionIdle(c); err != nil {
		return s.reconcileAdmission(ctx, session, key, identity, err)
	}
	s.mu.Lock()
	s.requests.admitting = TaskID(session, key)
	s.mu.Unlock()
	if err := s.prepareRequestModel(change); err != nil {
		return Task{}, err
	}
	if err := checkImageModel(c, request.Images); err != nil {
		return Task{}, err
	}
	release, available := s.options.Capacity.reserve()
	if !available {
		return Task{}, faults.New(diagcatalog.ResourceExhausted, diagcatalog.ServerTaskCapacity)
	}
	transferred := false
	defer func() {
		if !transferred {
			release()
		}
	}()
	task, duplicate, err := s.options.Ledger.Admit(change.ctx, session, key, identity)
	if err != nil || duplicate {
		return task, err
	}
	value, err := s.launch(c, task, request, release, host.Request(ctx))
	transferred = err == nil
	return value, err
}

func (s *Service) TaskStatus(ctx context.Context, id string) (Task, error) {
	ctx, done, err := s.beginOperation(ctx)
	if err != nil {
		return Task{}, err
	}
	defer done()
	s.mu.Lock()
	if r := s.requests.active[id]; r != nil {
		value := r.task
		s.mu.Unlock()
		return value, nil
	}
	if s.requests.last != nil && s.requests.last.ID == id {
		value := *s.requests.last
		s.mu.Unlock()
		return value, nil
	}
	s.mu.Unlock()
	value, err := s.options.Ledger.Get(ctx, id)
	if err != nil {
		if errors.Is(err, ErrTaskNotFound) {
			return Task{}, faults.New(diagcatalog.NotFound, diagcatalog.WrappedCause, err)
		}
		return Task{}, err
	}
	value = s.observedTask(value)
	// Reuse bounded terminal facts already retained by the process replay log.
	// The durable ledger deliberately stores admission, not a second run result.
	if value.Outcome == "" {
		value.Outcome = s.feed.outcome(s.options.WorkspaceID, id)
	}
	return value, nil
}

func (s *Service) Cancel(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	r, err := s.currentRequest(id)
	if err != nil {
		return err
	}
	r.task.Status = "canceling"
	r.cancel()
	s.publish(Event{Task: id, Record: eventKind("cancel_requested")})
	return nil
}

func (s *Service) currentRequest(id string) (*request, error) {
	if s.closed {
		return nil, faults.New(diagcatalog.Unavailable, diagcatalog.ServerServerIsShuttingDown)
	}
	r := s.requests.active[id]
	if r == nil {
		return nil, faults.New(diagcatalog.Conflict, diagcatalog.ServerRequestIsNoLongerActive)
	}
	return r, nil
}
