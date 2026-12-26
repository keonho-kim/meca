// Purpose: Admit current user instructions at serial decision and execution boundaries.
// Pattern: Request-owned input boundary.
// Usage: The serial owner polls its UI-independent queue before admitting new effects.
// Related: internal/agent/run/run.go, internal/tui/session/steering.go.
package run

import (
	"context"

	modelapi "github.com/keonho-kim/meca/internal/agent/model"
	runrecord "github.com/keonho-kim/meca/internal/agent/record"
	faults "github.com/keonho-kim/meca/internal/diagnostics/fault"
)

func (s *execution) admitInstructions(ctx context.Context) (bool, error) {
	changed, err := s.admitContext(ctx, "")
	if err != nil {
		return false, err
	}
	steered, err := s.steer(ctx)
	return changed || steered, err
}

func (s *execution) checkInstructions(ctx context.Context, revision uint64) error {
	if _, err := s.admitContext(ctx, ""); err != nil {
		return err
	}
	return s.checkSteering(ctx, revision)
}

// instructionGuard checks cooperative execution without receiving conversation
// inside an outstanding native call/result group.
type instructionGuard interface{ CheckUserDecision() error }

func (s *execution) checkSteering(ctx context.Context, revision uint64) error {
	if _, err := s.steer(ctx); err != nil {
		return err
	}
	if revision != s.instructionRevision || s.runner.Board.Urgent() {
		return faults.NewInstructionChanged()
	}
	if guard, ok := s.runner.Tools.(instructionGuard); ok {
		return guard.CheckUserDecision()
	}
	return nil
}

func (s *execution) steer(ctx context.Context) (bool, error) {
	if s.runner.PollSteering == nil {
		return false, nil
	}
	messages := s.runner.PollSteering()
	return len(messages) > 0, s.applyInstructions(ctx, messages)
}

func (s *execution) applyInstructions(ctx context.Context, messages []string) error {
	for _, text := range messages {
		position := s.order.Next()
		if err := s.save(ctx, modelapi.Message{Presentation: position, Role: "user", Content: text}); err != nil {
			return err
		}
		s.instructionRevision++
		s.commandReview = ""
		if err := s.readMentions(ctx, text); err != nil {
			return err
		}
		s.checkpoint.Objective = s.runner.Redact(text)
		s.context.webFetchUserInput = s.checkpoint.Objective
		if err := s.emit(runrecord.Event{Presentation: position, Kind: "user_message", Text: s.checkpoint.Objective}); err != nil {
			return err
		}
	}
	return nil
}

func (s *execution) continueSteered(ctx context.Context, reply modelapi.Response, observedThrough int) (bool, error) {
	if s.runner.PollSteering == nil {
		return false, nil
	}
	messages := s.runner.PollSteering()
	if len(messages) == 0 {
		return false, nil
	}
	if reply.Text != "" {
		if err := s.saveDecision(ctx, reply, observedThrough); err != nil {
			return false, err
		}
		if err := s.emit(runrecord.Event{Kind: "progress", Text: reply.Text}); err != nil {
			return false, err
		}
	}
	return true, s.applyInstructions(ctx, messages)
}
