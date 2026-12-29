// Purpose: Confirm durable completion and retire the live task with its terminal event.
// Pattern: Cancellation-independent readback boundary.
// Usage: The request owner verifies a failed final write before publishing persistence state.
// Related: internal/commands/server/execution.go, internal/storage/serverrequests/ledger.go.
package server

import (
	"context"
	"errors"
	"time"

	"github.com/keonho-kim/meca/internal/agent/run"
	"github.com/keonho-kim/meca/internal/agent/work"
	"github.com/keonho-kim/meca/internal/diagnostics"
	diagcatalog "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	faults "github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/runtime/receipt"
)

func (s *Service) confirmCompletion(ctx context.Context, task receipt.Task, cause error) error {
	if cause == nil {
		return nil
	}
	verify, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	actual, err := s.options.Ledger.Get(verify, task.ID)
	if err == nil && actual.ID == task.ID && actual.Session == task.Session && actual.Status == task.Status && actual.Error == task.Error && actual.Code == task.Code && actual.Persistence == receipt.PersistenceConfirmed {
		return nil
	}
	return errors.Join(cause, err)
}

// Persistence and redaction run outside the registry lock. Observers see the
// terminal event and the replacement of the live request in the same transition.
func (s *Service) completeRequest(ctx context.Context, r *request, result run.Result, err error, redact func(string) string) (receipt.Task, []*Conversation) {
	s.mu.Lock()
	if faults.IsPanic(err) {
		s.executionErr = err
	}
	task := r.task
	s.mu.Unlock()
	task.Status = string(result.Status)
	task.Outcome = string(result.End.Status)
	if task.Status == "" || task.Status == "running" {
		task.Status = diagcatalog.Interrupted
	}
	if err != nil {
		task.Error = clipped(faults.PublicMessage(err, redact), 4096)
	}
	task.Code = faults.Code(err)
	task.Persistence = receipt.PersistencePending
	flush, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	saveErr := s.options.Ledger.Finish(flush, task)
	cancel()
	saveErr = s.confirmCompletion(ctx, task, saveErr)
	if saveErr == nil {
		read, stop := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		task.HistoryThrough, saveErr = r.conversation.History.TimelineHead(read, task.Session)
		stop()
	}
	task.Persistence = receipt.PersistenceConfirmed
	if saveErr != nil {
		task.Persistence = receipt.PersistenceUncertain
		task.Code = diagcatalog.CompletionNotSaved
	}
	diagnostics.Log(ctx, diagcatalog.RequestFinished, "status", task.Status, "duration_ms", time.Since(r.started).Milliseconds(), "error_code", task.Code, "persistence", task.Persistence)
	if saveErr != nil {
		diagnostics.Log(ctx, diagcatalog.CompletionSaveFailed, "error_code", diagnostics.Code(saveErr))
	}
	end := &work.End{Status: result.End.Status, Reason: clipped(redact(result.End.Reason), 4096)}
	s.mu.Lock()
	if saveErr != nil {
		task.Error = clipped(diagcatalog.Text(diagcatalog.CompletionUncertain), 4096)
		s.closeErr = errors.Join(s.closeErr, saveErr)
		s.completionErr = saveErr
	}

	for _, draft := range r.drafts {
		draft.clearPreviews()
	}
	r.steering, r.drafts = nil, nil
	terminal := eventKind("request_finished")
	if r.final == nil {
		f := r.meter.Snapshot(true)
		r.final = &f
	}
	stats := r.statistics()
	terminal.Statistics = &stats
	terminal.ErrorCode = task.Code
	r.releaseCapacity()
	s.publish(Event{HistoryThrough: task.HistoryThrough, Outcome: end, Session: task.Session, Task: task.ID, Status: task.Status, Error: task.Error, Record: terminal})
	s.requests.finish(task)
	var retired []*Conversation
	if !s.changing {
		retired = s.idleJobs(r.conversation)
	}
	s.mu.Unlock()
	return task, retired
}
