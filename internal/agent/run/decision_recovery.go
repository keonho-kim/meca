// Purpose: Decide whether an unsuccessful generation may safely be retried.
// Pattern: Decision-scoped recovery state.
// Usage: drive retries only on nil and drops the prepared request before compaction.
// Related: internal/agent/run/loop.go, internal/agent/run/text_continuation.go, internal/agent/run/memory.go.
package run

import (
	"context"
	"errors"

	modelapi "github.com/keonho-kim/meca/internal/agent/model"
	runrecord "github.com/keonho-kim/meca/internal/agent/record"
	diagcatalog "github.com/keonho-kim/meca/internal/diagnostics/catalog"
)

type decisionRecovery struct {
	compacted, capacity, corrected, refitted bool
	revision                                 uint64
	growFrom                                 int
	limit                                    error
}

func (s *execution) recoverDecision(ctx context.Context, decision *decisionRequest, draft *replyDraft, retry *decisionRecovery, askErr error) error {
	if ctx.Err() != nil || errors.Is(askErr, errRuntimeRecord) {
		return askErr
	}
	if tail := draft.continuation; tail != nil {
		if errors.Is(askErr, tail.cause) {
			return askErr
		}
		return errors.Join(tail.cause, askErr)
	}
	var limit *modelapi.OutputLimitError
	if errors.As(askErr, &limit) {
		if decision.request.MaxOutput != 0 || !limit.TokenLimit || decision.instructionRevision != s.instructionRevision {
			return askErr
		}
		b := decision.prepared.Budget
		s.output.Observe(int64(b.OutputTokens))
		if draft.truncatedText && (b.InputTokens > 0 || draft.priorInput > 0) {
			draft.continuation = &textContinuation{text: draft.output.text, priorInput: draft.priorInput, revision: decision.instructionRevision, cause: askErr}
			return nil
		}
		if limit.PartialTool && draft.output.text == "" {
			if tail := s.resumeCode(limit, askErr); tail != nil {
				draft.continuation = tail
				return nil
			}
		}
		// No operation has been dispatched. Retry an incomplete tool or
		// reasoning-only response once, and only with more actual space.
		if b.Expandable && draft.output.text == "" && retry.growFrom == 0 {
			retry.growFrom, retry.limit, retry.revision = b.OutputTokens, askErr, s.instructionRevision
			return nil
		}
		return askErr
	}
	var malformed *modelapi.ToolCallError
	if errors.As(askErr, &malformed) {
		s.result.HadToolFailure = true
	}
	empty := errors.Is(askErr, errEmptyReply)
	if !empty && malformed == nil && draft.output.bytes() != 0 {
		return askErr
	}
	if handled, imageErr := s.recoverImages(ctx, askErr); handled {
		return imageErr
	}
	var capacity *modelapi.ContextLimitError
	if !retry.capacity && errors.As(askErr, &capacity) && !capacity.Partial {
		if s.output.Refit(capacity, decision.prepared.Budget.Window) && !retry.refitted && decision.request.MaxOutput == 0 {
			retry.refitted = true
			return nil
		}
		if s.shedOptionalContext() {
			return nil
		}
		retry.capacity = true
		*decision = decisionRequest{}
		if err := s.compactMemory(ctx, modelapi.InputBudget{}, capacity, nil); err != nil {
			return errors.Join(askErr, err)
		}
		retry.compacted = true
		return nil
	}
	if (!empty && malformed == nil) || retry.corrected {
		return askErr
	}
	retry.corrected = true
	notice := diagcatalog.RunRetryInvalidToolCall
	if empty {
		notice = diagcatalog.RunRetryEmptyReply
		s.checkpoint.Observation = "The previous decision ended without an answer or tool call. Provide the final answer or the native tool call needed for the current task."
	} else {
		s.checkpoint.Observation = "The previous response contained an invalid tool call. No operations from that response executed. Reconsider the next response from the user's requested outcome; a further tool call is appropriate only if it is still needed. Validation error: " + s.runner.Redact(askErr.Error())
	}
	if err := s.save(ctx, modelapi.Message{Role: "system", Content: s.checkpoint.Observation}); err != nil {
		return err
	}
	return s.emit(runrecord.Event{Kind: "retry", Text: diagcatalog.Text(notice)})
}
