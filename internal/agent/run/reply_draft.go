// Purpose: Keep the visible reply stable across attempts at one model decision.
// Pattern: Decision-owned snapshot with an attempt-local prefix check.
// Usage: Steering and terminal cancellation preserve incomplete output in the original turn.
// Related: internal/agent/run/generate.go, internal/agent/run/loop.go, internal/commands/server/stream_projection.go.
package run

import (
	"context"
	"strings"
	"time"

	modelapi "github.com/keonho-kim/meca/internal/agent/model"
	runrecord "github.com/keonho-kim/meca/internal/agent/record"
)

type replyOutput struct{ text, thinking string }

func (o replyOutput) bytes() int64 { return int64(len(o.text) + len(o.thinking)) }

func (o replyOutput) visible(hideThinking bool) replyOutput {
	if hideThinking {
		o.thinking = ""
	}
	return o
}

type replyDraft struct {
	truncatedText bool
	priorInput    int64
	continuation  *textContinuation
	presentation  string
	output        replyOutput
}

type replyReplay struct{ catchingUp, different bool }

func (r *replyReplay) accepts(previous, next replyOutput) bool {
	if r.different {
		return false
	}
	if !r.catchingUp {
		return true
	}
	if len(next.text) < len(previous.text) || len(next.thinking) < len(previous.thinking) {
		return false
	}
	// Compare the retained prefixes once when both channels catch up.
	r.catchingUp = false
	r.different = !strings.HasPrefix(next.text, previous.text) || !strings.HasPrefix(next.thinking, previous.thinking)
	return !r.different
}

// sealDraft seals the partial presentation without acknowledging unseen
// observations, accepting a final answer or replaying partial native calls.
func (s *execution) sealDraft(ctx context.Context) error {
	if s.draft.presentation == "" {
		return nil
	}
	s.presentation = s.draft.presentation
	output := s.draft.output
	s.draft = replyDraft{}
	if err := s.recordReply(ctx, output.text, output.thinking, true); err != nil {
		return err
	}
	if s.replyMemory != nil {
		if err := s.replyMemory.Resize(0); err != nil {
			return err
		}
	}
	if !s.runner.HideThinking && output.thinking != "" {
		if err := s.emit(runrecord.Event{Kind: "thinking", Thinking: output.thinking}); err != nil {
			return err
		}
	}
	// Peer progress is a public contribution. An unfinished draft stays private.
	if output.text != "" && s.runner.PollSteering != nil {
		if err := s.emit(runrecord.Event{Kind: "progress", Text: output.text}); err != nil {
			return err
		}
	}
	s.presentation = ""
	return nil
}

func (s *execution) recordReply(ctx context.Context, text, thinking string, interrupted bool) error {
	if interrupted {
		thinking = s.runner.Redact(thinking)
	}
	if thinking == "" && (!interrupted || text == "") {
		return nil
	}
	flush, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	thought := runrecord.Event{Kind: "thinking", Thinking: thinking}
	if interrupted && text != "" {
		draft := modelapi.Message{Role: "assistant", Content: text, Incomplete: true}
		if thinking != "" {
			return s.save(flush, draft, thought)
		}
		return s.save(flush, draft)
	}
	return s.record(flush, thought)
}
