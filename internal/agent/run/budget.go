// Purpose: Release scarce model slots before waiting for other work.
// Pattern: Request-owned resource lifetime.
// Usage: Decision preparation, sampling, retries and compaction share one slot.
// Related: internal/agent/run/decision_request.go, internal/agent/run/usage.go.
package run

import (
	"context"
	"time"

	"github.com/keonho-kim/meca/internal/diagnostics"
)

// One permit covers preparation and transmission. Compaction, sampling and
// retries can also enter directly without a prepared decision.
func (s *execution) acquireModel(ctx context.Context) error {
	if s.releaseSlot != nil || s.runner.AcquireModel == nil {
		return nil
	}
	start := time.Now()
	release, err := s.runner.AcquireModel(ctx)
	diagnostics.Phase(ctx, "model_queue", start)
	s.statistics.AddTiming(time.Since(start), 0)
	s.traceSwarm(ctx, "model_slot", "duration_ms", time.Since(start).Milliseconds())
	if err != nil {
		return err
	}
	s.releaseSlot = release
	return nil
}

func (s *execution) releaseModel() {
	if s.releaseSlot != nil {
		s.releaseSlot()
		s.releaseSlot = nil
	}
}
