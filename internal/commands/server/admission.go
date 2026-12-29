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
	"github.com/keonho-kim/meca/internal/runtime/receipt"
)

func (s *Service) existingRequest(ctx context.Context, session, key string, digest [32]byte) (receipt.Task, bool, error) {
	original, err := s.options.Ledger.Match(ctx, session, key, digest)
	if errors.Is(err, receipt.ErrTaskNotFound) {
		return receipt.Task{}, false, nil
	}
	if err != nil {
		return receipt.Task{}, false, err
	}
	return s.observedTask(original), true, nil
}

// An overlapping submit can win while this client resolves files or waits
// at the admission gate. Resolve that winner before reporting contention.
func (s *Service) reconcileAdmission(ctx context.Context, session, key string, digest [32]byte, err error) (receipt.Task, error) {
	if code := faults.Code(err); code == diagcatalog.Conflict || code == diagcatalog.ResourceExhausted {
		if task, found, cause := s.existingRequest(ctx, session, key, digest); cause != nil || found {
			return task, cause
		}
	}
	return receipt.Task{}, err
}

func (s *Service) observedTask(value receipt.Task) receipt.Task {
	s.mu.Lock()
	defer s.mu.Unlock()
	if live, ok := s.requests.find(value.ID); ok {
		return live
	}
	if s.requests.admitting == value.ID && value.Status == diagcatalog.Interrupted && value.Persistence == receipt.PersistenceUncertain {
		// This process still owns the handoff after durable admission. Only an
		// unowned accepted record is evidence of an interrupted previous process.
		value.Status = "accepted"
		value.Code = ""
		value.Persistence = receipt.PersistencePending
	}
	return value
}
