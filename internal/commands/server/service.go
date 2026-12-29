// Purpose: Own server state and process-scoped dependencies without performing I/O under its mutex.
// Pattern: Application service with explicit resource ownership.
// Usage: Transport commands call use cases; lifecycle.go closes all owned operations and sessions.
// Related: internal/commands/server/operations.go, internal/commands/server/lifecycle.go.
package server

import (
	"context"
	"sync"

	"github.com/keonho-kim/meca/internal/config"
	diagcatalog "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	faults "github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/tools/workspacegate"
)

type Service struct {
	requests      requestRegistry
	conversations conversationRegistry
	fileMutations map[string]chan struct{}
	workspace     workspacegate.Gate
	mu            sync.Mutex
	ctx           context.Context
	cancel        context.CancelFunc
	options       Options
	attachments   map[string]*attachment
	changing      bool
	closed        bool
	closeDone     chan struct{}
	closeErr      error
	completionErr error
	executionErr  error
	workers       sync.WaitGroup
	feed          *eventLog
}

func New(ctx context.Context, options Options) (*Service, error) {
	if options.Concurrency == 0 {
		options.Concurrency = 1
	}
	if options.Concurrency < 1 {
		return nil, faults.New(diagcatalog.InvalidArgument, diagcatalog.ServerConcurrencyRange)
	}
	if options.Open == nil || options.List == nil || options.PrepareModel == nil || options.UpdateConfig == nil || options.Ledger == nil {
		return nil, faults.New(diagcatalog.InvalidArgument, diagcatalog.ServerServerIODependenciesAreRequired)
	}
	ctx, cancel := context.WithCancel(ctx)
	feed := options.Feed
	if feed == nil {
		feed = newEventLog()
	}
	service := &Service{ctx: ctx, cancel: cancel, options: options, closeDone: make(chan struct{}), feed: feed, requests: requestRegistry{admissions: make(chan struct{}, 1)}}
	if options.MCP != nil {
		options.MCP.SetInputHandler(func() { service.notice("", "mcp_input") })
	}
	return service, nil
}

func (s *Service) currentConfig() config.Config {
	if s.options.CurrentConfig != nil {
		return s.options.CurrentConfig()
	}
	return s.options.Config
}

func (s *Service) Busy() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.changing || len(s.requests.active) > 0 || len(s.attachments) > 0 || s.completionErr != nil || s.executionErr != nil
}

// Notifications carry no input, reply or objective. Authorized clients refresh current state.
func (s *Service) notice(id, kind string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.closed {
		s.publish(Event{Session: id, Record: eventKind(kind)})
	}
}
