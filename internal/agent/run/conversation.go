// Purpose: Save request and recovery context before decision work and settle all owned work on exit.
// Pattern: Request lifecycle boundary.
// Usage: Runner.Run starts the conversation and defers close after successful resource assembly.
// Related: internal/agent/run/start.go, internal/agent/run/settle.go, internal/agent/run/commands.go.
package run

import (
	"context"
	"errors"
	"time"

	contextbuild "github.com/keonho-kim/meca/internal/agent/context"
	modelapi "github.com/keonho-kim/meca/internal/agent/model"
	runrecord "github.com/keonho-kim/meca/internal/agent/record"
	toolapi "github.com/keonho-kim/meca/internal/agent/tool"
)

func (s *execution) startConversation(ctx context.Context, input string) error {
	r := s.runner
	if commands, ok := r.Tools.(toolapi.CommandExecutor); ok {
		commands.BeginCommands(ctx)
	}
	if previous := r.PreviousRun; previous != nil && (previous.Status == runrecord.Interrupted || previous.Status == runrecord.Stopped) {
		if err := s.restoreHistory(ctx); err != nil {
			return err
		}
		// Restore a missing checkpoint instruction, never duplicate a retained one.
		note := "Previous run interrupted. Check partial effects before continuing."
		if previous.Objective != s.checkpoint.Objective && !contextbuild.ContainsRequest(s.context.messages, previous.Objective) {
			note += "\nPrevious request: " + previous.Objective
		}
		if previous.Observation != "" {
			note += "\nLast observed outcome: " + previous.Observation
		}
		if previous.Blocker != "" {
			note += "\nObserved blocker: " + previous.Blocker
		}
		if err := s.save(ctx, modelapi.Message{Role: "system", Content: note}); err != nil {
			return err
		}
	}
	if !r.Resume {
		if err := s.save(ctx, modelapi.Message{Role: "user", Content: input, Images: r.Images}); err != nil {
			return err
		}
		s.context.webFetchUserInput = s.checkpoint.Objective
	}
	s.runner.Images = nil
	for _, doc := range r.SkillReads {
		s.allowExplicitSkill(doc.ID)
		if err := s.saveSkillRead(ctx, doc); err != nil {
			return err
		}
	}
	if err := s.readMentions(ctx, input); err != nil {
		return err
	}
	if r.DiscoverSkills != nil {
		s.context.skillCatalog = r.DiscoverSkills(ctx)
	}
	return ctx.Err()
}

func (s *execution) close(ctx context.Context, cause error) error {
	cause = errors.Join(cause, s.stopCommands(ctx))
	if owner, ok := s.runner.Tools.(interface{ EndObservations(context.Context) error }); ok {
		cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
		cause = errors.Join(cause, owner.EndObservations(cleanup))
		cancel()
	}
	return s.settle(ctx, cause)
}
