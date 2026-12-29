// Purpose: Advance native model decisions, recovery and effects until a final response is ready.
// Pattern: Serial decision loop over one prepared execution.
// Usage: Runner.Run calls drive after conversation admission; owned cleanup remains outside the loop.
// Related: internal/agent/run/run.go, internal/agent/run/codemode.go, internal/agent/run/finish.go.
package run

import (
	"context"
	"errors"

	diagcatalog "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	faults "github.com/keonho-kim/meca/internal/diagnostics/fault"
)

var errEmptyReply = faults.Errorf(diagcatalog.RunEmptyReply)

func (s *execution) drive(ctx context.Context) (resultErr error) {
	var err error
	var draft replyDraft
	if d := s.runner.Delegation; d != nil {
		defer d.Close()
	}
	defer s.releaseModel()
	defer func() {
		if resultErr != nil && draft.output.bytes() != 0 {
			s.presentation = draft.presentation
			resultErr = errors.Join(resultErr, s.recordReply(ctx, draft.output.text, draft.output.thinking, true))
		}
	}()
	var retry decisionRecovery
	for {
		// Discard stale preparations before readmitting the latest input.
		s.releaseModel()
		if _, err = s.collectCommands(ctx); err != nil {
			return err
		}
		changed, err := s.admitInstructions(ctx)
		if err != nil {
			return err
		}
		if s.joinBatch {
			s.joinBatch = false
			if !changed {
				if err := s.awaitChildren(ctx); err != nil {
					return err
				}
				continue
			}
		}
		if err = s.admitChannel(ctx); err != nil {
			return err
		}
		if d := s.runner.Delegation; d != nil && d.Ready() {
			if err := s.awaitChildren(ctx); err != nil {
				return err
			}
			continue
		}
		if tail := draft.continuation; tail != nil && tail.revision != s.instructionRevision {
			// The new instruction needs an ordinary tool-enabled decision.
			// Keep the visible draft until that decision produces a validated replacement.
			draft.continuation, draft.truncatedText = nil, false
			retry.corrected = false
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		s.checkpoint.Phase = "decision"
		s.checkpoint.Tool = ""
		if err = s.persist(ctx); err != nil {
			return err
		}
		var decision decisionRequest
		reply, again, err := s.nextDecision(ctx, &decision, &draft, &retry)
		if err != nil {
			return err
		}
		if again {
			continue
		}
		if len(reply.Calls) > 0 {
			if err := s.handleToolDecision(ctx, &decision, reply); err != nil {
				return err
			}
			continue
		}
		again, err = s.settleAnswer(ctx, &decision, reply)
		if err != nil || !again {
			return err
		}
	}
}
