// Purpose: Preserve the final model report and its completed continuation state.
// Pattern: Execution completion transition.
// Usage: The single loop calls finish for a response without native calls.
// Related: internal/agent/run/run.go, internal/agent/model/model.go.
package run

import (
	"context"
	"strings"
	"unicode/utf8"

	modelapi "github.com/keonho-kim/meca/internal/agent/model"
	runrecord "github.com/keonho-kim/meca/internal/agent/record"
	diagcatalog "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	faults "github.com/keonho-kim/meca/internal/diagnostics/fault"
)

// settleAnswer is the publication boundary. Return true if this answer
// became progress or if a peer handed off work during publication.
func (s *execution) settleAnswer(ctx context.Context, d *decisionRequest, reply modelapi.Response) (bool, error) {
	joining := s.runner.Delegation != nil && s.runner.Delegation.Pending()
	if !joining && s.runner.Board.Unread() {
		return true, s.saveDecision(ctx, reply, d.supplied)
	}
	if changed, err := s.continueInstructions(ctx, reply, d.supplied); changed || err != nil {
		return changed, err
	}
	if d.commandRevision != s.commandRevision {
		return true, nil
	}
	if pending, err := s.pendingCommands(ctx); pending || err != nil {
		return pending, err
	}
	if joining {
		if err := s.saveProgress(ctx, reply, d.supplied); err != nil {
			return false, err
		}
		return true, s.awaitChildren(ctx)
	}
	if s.runner.Delegated && s.runner.OnAnswer == nil && !s.runner.Board.Seal() {
		return true, s.saveDecision(ctx, reply, d.supplied)
	}
	if err := s.finish(ctx, reply, d.supplied); err != nil || s.runner.OnAnswer == nil {
		return false, err
	}
	again, err := s.runner.OnAnswer(ctx, s.result.Text)
	if err != nil || !again {
		return false, err
	}
	s.result.Text = ""
	s.result.MessageRef = runrecord.MessageReference{}
	s.checkpoint.Status = "running"
	return true, nil
}

func (s *execution) saveProgress(ctx context.Context, reply modelapi.Response, observedThrough int) error {
	if err := s.saveDecision(ctx, reply, observedThrough); err != nil {
		return err
	}
	return s.emit(runrecord.Event{Kind: "progress", Text: reply.Text})
}

func (s *execution) finish(ctx context.Context, reply modelapi.Response, observedThrough int) error {
	text := strings.TrimSpace(reply.Text)
	if text == "" || !utf8.ValidString(text) {
		return faults.Errorf(diagcatalog.RunModelCompletedWithAnEmptyOrInvalid)
	}
	// Trimming a pathological padded reply can leave a tiny final value holding
	// megabytes alive in the result, history and presentation layers.
	if len(reply.Text) > 64<<10 && len(text) < len(reply.Text)/2 {
		text = strings.Clone(text)
	}
	s.checkpoint.Status = runrecord.Answered
	s.result.Text = text
	s.result.MessageRef = runrecord.MessageReference{}
	m := modelapi.Message{Role: "assistant", Content: text, PreserveObservations: s.checkpoint.Phase == "reporting"}
	if !m.PreserveObservations {
		m.Reasoning, m.ReasoningState = reply.Reasoning, reply.ReasoningState
	}
	var ref runrecord.MessageReference
	if err := s.saveEntries(ctx, []runrecord.Entry{{Message: &m, MessageReceipt: &ref}}); err != nil {
		return err
	}
	if m.Content == text {
		s.result.MessageRef = ref
	}
	if !m.PreserveObservations {
		s.acknowledgeObservations(observedThrough)
	}
	return s.emit(runrecord.Event{Kind: "response", Text: text})
}
