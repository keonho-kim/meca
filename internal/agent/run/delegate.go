// Purpose: Consume completed Swarm reports when a parent pauses or resumes.
// Pattern: Event-driven decision boundary.
// Usage: The parent loop releases inference before waiting.
// Related: internal/commands/teamrequest/reports.go.
package run

import (
	"context"

	"github.com/keonho-kim/meca/internal/agent/model"
)

func (s *execution) awaitChildren(ctx context.Context) error {
	s.traceSwarm(ctx, "collect_start")
	body, err := s.runner.Delegation.Await(ctx)
	s.traceSwarm(ctx, "collect_end")
	if err != nil || body == "" {
		return err
	}
	// A child posts its evidence before settling. Admit those messages
	// first so the child's final report remains its latest observation.
	if err := s.admitChannel(ctx); err != nil {
		return err
	}
	// The context projection treats system observations as untrusted evidence.
	return s.save(ctx, model.Message{Role: "system", ToolName: "swarm", Content: body})
}
