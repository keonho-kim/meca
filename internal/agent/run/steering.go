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

// A direct consumer stages input until its partial answer is durable. Team
// peers receive a broadcast and read the same instruction from the room.
type decisionInput struct {
	ready       <-chan struct{}
	messages    []string
	interrupted bool
}

func (s *execution) admitInstructions(ctx context.Context) (bool, error) {
	changed, err := s.admitContext(ctx, "")
	if err != nil {
		return false, err
	}
	steered, err := s.steer(ctx)
	return changed || steered, err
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
	if len(messages) == 0 {
		return nil
	}
	if err := s.sealDraft(ctx); err != nil {
		return err
	}
	for _, text := range messages {
		position := s.order.Next()
		if err := s.save(ctx, modelapi.Message{Presentation: position, Role: "user", Content: text}); err != nil {
			return err
		}
		s.instructionRevision++
		if err := s.activateInstruction(ctx, text, position); err != nil {
			return err
		}
	}
	return nil
}

// The Team inbox already published the user's message. Only direct steering
// supplies a presentation position for a new event.
func (s *execution) activateInstruction(ctx context.Context, text, position string) error {
	s.commandReview = ""
	s.checkpoint.Objective = s.runner.Redact(text)
	s.context.webFetchUserInput = s.checkpoint.Objective
	if position != "" {
		if err := s.emit(runrecord.Event{Presentation: position, Kind: "user_message", Text: s.checkpoint.Objective}); err != nil {
			return err
		}
	}
	return s.readMentions(ctx, text)
}

// Commit peer observations with their cursor first. For private input, save
// the preceding assistant response before appending the incoming user text.
func (s *execution) continueInstructions(ctx context.Context, reply modelapi.Response, observedThrough int) (bool, error) {
	reconsider, err := s.admitContext(ctx, reply.Text)
	if err != nil {
		return false, err
	}
	var messages []string
	if !reconsider && s.runner.PollSteering != nil {
		messages = s.runner.PollSteering()
	}
	if !reconsider && len(messages) == 0 {
		return false, nil
	}
	if reply.Text != "" {
		if err := s.saveProgress(ctx, reply, observedThrough); err != nil {
			return false, err
		}
	}
	return true, s.applyInstructions(ctx, messages)
}
