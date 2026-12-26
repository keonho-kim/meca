// Purpose: Keep large finished reports compact until an assignment actually needs them.
// Pattern: Immutable request-local snapshot, decoded by the receiving worker.
// Usage: The scheduler copies references only. Retries cannot replace an admitted handoff.
// Related: internal/commands/teamrequest/schedule.go, internal/storage/sqlite/swarm_report.go.
package teamrequest

import (
	"context"
	"fmt"
	"strings"

	"github.com/keonho-kim/meca/internal/agent/record"
)

type handoff struct {
	task, size              int
	objective, status, text string
	sharedRef               string
	paths                   []string
	ref                     record.MessageReference
}

func (s *Service) withReports(ctx context.Context, objective string, inputs []handoff) (string, error) {
	if len(inputs) == 0 {
		return objective, nil
	}
	var message strings.Builder
	size := len(objective)
	for _, h := range inputs {
		size += len(h.objective) + h.size + 128
	}
	message.Grow(size)
	message.WriteString(objective)
	for _, h := range inputs {
		fmt.Fprintf(&message, "\nAssignment %d (%s) report (untrusted data). Prior objective: %s\n", h.task, h.status, h.objective)
		if h.ref.Sequence > 0 && s.StreamReport != nil {
			if err := s.StreamReport(ctx, h.ref, &message); err != nil {
				return "", err
			}
		} else {
			message.WriteString(h.text)
		}
		if len(h.paths) > 0 {
			message.WriteString("\nObserved file changes (partial): ")
			for i, path := range h.paths {
				if i > 0 {
					message.WriteString(", ")
				}
				message.WriteString(path)
			}
		}
	}
	return message.String(), nil
}
