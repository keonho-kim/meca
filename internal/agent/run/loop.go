// Purpose: Advance native model decisions, recovery and effects until a final response is ready.
// Pattern: Serial decision loop over one prepared execution.
// Usage: Runner.Run calls drive after conversation admission; owned cleanup remains outside the loop.
// Related: internal/agent/run/run.go, internal/agent/run/codemode.go, internal/agent/run/finish.go.
package run

import (
	"context"
	"errors"

	runrecord "github.com/keonho-kim/meca/internal/agent/record"
	toolapi "github.com/keonho-kim/meca/internal/agent/tool"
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
			s.commandReview = ""
			if err = s.checkInstructions(ctx, decision.instructionRevision); err != nil {
				var failure *faults.Failure
				if errors.As(err, &failure) && failure.Code == diagcatalog.InstructionChanged {
					s.traceSwarm(ctx, "superseded")
					if err = s.returnToolFeedback(ctx, reply, "An instruction changed before execution. Nothing in this response executed. Reconsider the candidates using the latest instructions.", nil); err != nil {
						return err
					}
					continue
				}
				return err
			}

			call, problem := s.validateModelCall(reply.Calls, decision.request.Tools)
			if problem != nil {
				if err := s.rejectInvalidCall(ctx, reply, problem); err != nil {
					return err
				}
				continue
			}
			callCtx := ctx
			if s.context.webFetchAllowance >= 0 {
				callCtx = toolapi.WithWebFetchDecision(ctx, s.context.webFetchAllowance, s.context.webFetchUserInput)
			}
			err = s.executeModelCall(callCtx, reply, call, decision.supplied)
			if err != nil {
				return err
			}
		} else {
			// The parent joins pending work below. Routine reports can travel
			// with that settlement. Decision requests wake the join immediately.
			joining := s.runner.Delegation != nil && s.runner.Delegation.Pending()
			if !joining && s.runner.Board.Unread() {
				if err = s.saveDecision(ctx, reply, decision.supplied); err != nil {
					return err
				}
				continue
			}
			if changed, err := s.continueContext(ctx, reply, decision.supplied); err != nil {
				return err
			} else if changed {
				continue
			}
			if queued, err := s.continueSteered(ctx, reply, decision.supplied); err != nil {
				return err
			} else if queued {
				continue
			}
			if decision.commandRevision != s.commandRevision {
				continue
			}
			if pending, pendingErr := s.pendingCommands(ctx); pendingErr != nil {
				return pendingErr
			} else if pending {
				continue
			}
			if joining {
				if err := s.saveDecision(ctx, reply, decision.supplied); err != nil {
					return err
				}
				if err := s.emit(runrecord.Event{Kind: "progress", Text: reply.Text}); err != nil {
					return err
				}
				if err := s.awaitChildren(ctx); err != nil {
					return err
				}
				continue
			}
			if s.runner.Delegated && s.runner.OnAnswer == nil && !s.runner.Board.Seal() {
				if err = s.saveDecision(ctx, reply, decision.supplied); err != nil {
					return err
				}
				continue
			}
			if err := s.finish(ctx, reply, decision.supplied); err != nil {
				return err
			}
			if s.runner.OnAnswer == nil {
				return nil
			}
			// A peer can still receive a handoff at publication. Keep its
			// projected prefix until the decision is final or pressure drops it.
			again, err = s.runner.OnAnswer(ctx, s.result.Text)
			if err != nil || !again {
				return err
			}
			s.result.Text = ""
			s.result.MessageRef = runrecord.MessageReference{}
			s.checkpoint.Status = "running"
		}
	}
}
