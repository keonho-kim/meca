// Purpose: Read shared replay/terminal facts and snapshot the selected workspace independently.
// Pattern: Cancellable replay reader.
// Usage: SSE, socket and RPC observers call NextTask and ReplayTask.
// Related: internal/commands/server/events.go, internal/commands/server/snapshot.go.
package server

import (
	"context"
	"strconv"
	"strings"

	diagcatalog "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	faults "github.com/keonho-kim/meca/internal/diagnostics/fault"
)

func (f *eventLog) outcome(workspace, id string) string {
	f.mu.Lock()
	defer f.mu.Unlock()
	for index := f.count - 1; index >= 0; index-- {
		value := f.event(index)
		if value.Workspace == workspace && value.Task == id && value.Outcome != nil && value.Record.Kind == "request_finished" {
			return string(value.Outcome.Status)
		}
	}
	return ""
}

func (s *Service) Next(ctx context.Context, cursor string) (Batch, error) {
	return s.NextTask(ctx, cursor, "")
}

func (s *Service) NextTask(ctx context.Context, cursor, taskID string) (Batch, error) {
	for {
		batch, changed, err := s.readEvents(cursor, taskID, true)
		if changed == nil {
			return batch, err
		}
		select {
		case <-ctx.Done():
			return Batch{}, ctx.Err()
		case <-changed:
		}
	}
}

// Replay validates a cursor and reads available events without waiting. SSE
// uses it to establish response headers even when the subscriber is caught up.
func (s *Service) Replay(cursor string) (Batch, error) { return s.ReplayTask(cursor, "") }

func (s *Service) ReplayTask(cursor, taskID string) (Batch, error) {
	batch, _, err := s.readEvents(cursor, taskID, false)
	return batch, err
}

// Register a waiting reader under the same feed lock as the cursor check.
// Other workspaces can publish to the feed independently of this service.
func (s *Service) readEvents(cursor, taskID string, wait bool) (Batch, <-chan struct{}, error) {
	var epoch string
	var sequence uint64
	if cursor != "" {
		before, raw, ok := strings.Cut(cursor, ":")
		n, err := strconv.ParseUint(raw, 10, 64)
		if !ok || err != nil || len(before) != 26 {
			return Batch{}, nil, faults.New(diagcatalog.InvalidArgument, diagcatalog.ServerInvalidEventCursor)
		}
		epoch, sequence = before, n
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	f := s.feed
	f.mu.Lock()
	// Sequences are contiguous, so the oldest replayable cursor is the
	// sequence immediately before the retained suffix.
	floor := f.sequence - uint64(f.count)
	if cursor == "" || epoch != f.epoch || sequence < floor {
		f.mu.Unlock()
		value := s.snapshotPage(taskID, "", 32)
		return Batch{Snapshot: &value}, nil, nil
	}
	defer f.mu.Unlock()
	if sequence > f.sequence {
		return Batch{}, nil, faults.New(diagcatalog.InvalidArgument, diagcatalog.ServerEventCursorIsAheadOfThisServer)
	}
	if sequence == f.sequence {
		if !wait {
			return Batch{}, nil, nil
		}
		if s.closed {
			return Batch{}, nil, faults.New(diagcatalog.Unavailable, diagcatalog.ServerServerIsShuttingDown)
		}
		if f.changed == nil {
			f.changed = make(chan struct{})
		}
		return Batch{}, f.changed, nil
	}
	start := int(sequence - floor)
	values := make([]Event, min(32, f.count-start))
	for i := range values {
		values[i] = *f.event(start + i)
	}
	return Batch{Events: values}, nil, nil
}
