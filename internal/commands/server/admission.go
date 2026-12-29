// Purpose: Resolve durable duplicate requests across concurrent admission and completion transitions.
// Pattern: Ledger lookup followed by a short state reconciliation.
// Usage: Start retries lookups after a competing admission; TaskStatus reconciles disk observations with live ownership.
// Related: internal/commands/server/tasks.go, internal/storage/serverrequests/ledger.go.
package server

import (
	"context"
	"errors"

	diagcatalog "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	faults "github.com/keonho-kim/meca/internal/diagnostics/fault"
)

func (s *Service) existingRequest(ctx context.Context, session, key string, digest [32]byte) (Task, bool, error) {
	_, err := s.options.Ledger.Get(ctx, TaskID(session, key))
	if errors.Is(err, ErrTaskNotFound) {
		return Task{}, false, nil
	}
	if err != nil {
		return Task{}, false, err
	}
	// Admit checks the original digest; it must never be called for an absent
	// record while a different request or configuration owns the idle reservation.
	original, _, err := s.options.Ledger.Admit(ctx, session, key, digest)
	if err != nil {
		return Task{}, true, err
	}
	return s.observedTask(original), true, nil
}

// An overlapping submit can win while this client resolves files or waits
// at the admission gate. Resolve that winner before reporting contention.
func (s *Service) reconcileAdmission(ctx context.Context, session, key string, digest [32]byte, err error) (Task, error) {
	if code := faults.Code(err); code == diagcatalog.Conflict || code == diagcatalog.ResourceExhausted {
		if task, found, cause := s.existingRequest(ctx, session, key, digest); cause != nil || found {
			return task, cause
		}
	}
	return Task{}, err
}

func (s *Service) observedTask(value Task) Task {
	s.mu.Lock()
	defer s.mu.Unlock()
	if r := s.requests.active[value.ID]; r != nil {
		return r.task
	}
	if s.requests.last != nil && s.requests.last.ID == value.ID {
		return *s.requests.last
	}
	if s.requests.admitting == value.ID && value.Status == diagcatalog.Interrupted {
		// This process still owns the handoff after durable admission. Only an
		// unowned accepted record is evidence of an interrupted previous process.
		value.Status = "accepted"
		value.Code = ""
		value.Persistence = PersistencePending
	}
	return value
}
