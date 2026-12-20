// Purpose: Settle every run exit into typed outcomes and observed effects before releasing request resources.
// Pattern: Terminal state transition.
// Usage: Runner.Run defers settle after establishing its checkpoint.
// Related: internal/agent/run/run.go, internal/agent/session/request.go.
package run

import (
	"context"
	"errors"
	"time"

	diagcatalog "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	faults "github.com/keonho-kim/meca/internal/diagnostics/fault"

	runrecord "github.com/keonho-kim/meca/internal/agent/record"
	"github.com/keonho-kim/meca/internal/agent/work"
)

func (s *execution) settle(ctx context.Context, runErr error) error {
	s.finishState(runErr)
	if err := s.result.Facts.Check(); err != nil {
		runErr = errors.Join(runErr, err)
	}
	flush, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	return errors.Join(runErr, s.persist(flush))
}

func (s *execution) finishState(runErr error) {
	if runErr != nil {
		end := work.End{Status: work.Failed, Reason: s.runner.Redact(runErr.Error())}
		s.checkpoint.Status = runrecord.Stopped
		class := diagcatalog.Semantic(faults.Code(runErr))
		switch {
		case class == diagcatalog.PersistenceFailed || class == diagcatalog.IntegrityFailed || class == diagcatalog.CompletionNotSaved:
			end.Status = work.Failed
		case diagcatalog.Semantic(faults.Code(runErr)) == diagcatalog.Canceled, diagcatalog.Semantic(faults.Code(runErr)) == diagcatalog.DeadlineExceeded:
			end.Status = work.Interrupted
			s.checkpoint.Status = runrecord.Interrupted
		}
		s.checkpoint.End = &end
		s.checkpoint.ReportReason = end.Reason
	}
	if s.checkpoint.End == nil {
		status := work.Failed
		if s.checkpoint.Status == runrecord.Answered {
			status = work.Completed
		}
		s.checkpoint.End = &work.End{Status: status, Reason: s.checkpoint.ReportReason}
	}
	s.checkpoint.Phase = "finished"
	s.result.Status, s.result.End = s.checkpoint.Status, *s.checkpoint.End
	s.result.Facts = s.checkpoint.Work
	if runErr != nil {
		s.result.Text = "작업을 중단했습니다.\n" + s.result.Facts.Describe() + "- 종료 사유: " + s.checkpoint.End.Reason
	}
}
