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
