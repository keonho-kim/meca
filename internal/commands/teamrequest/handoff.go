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

// Assemble the objective, inherited results and delivery instructions in a single
// owned buffer. Large user text and prior objectives never pass through fmt.
func (s *Service) childInput(ctx context.Context, t assignment, scope string, inputs []handoff) (string, error) {
	var message strings.Builder
	fmt.Fprintf(&message, "Assignment %d. ", t.id)
	if t.Session != "" {
		message.WriteString("Resume. Check partial effects before retrying. ")
	}
	if scope != "" {
		fmt.Fprintf(&message, "Working directory: %s/. Use paths relative to it. ", scope)
	}
	if len(t.Share) > 0 {
		message.WriteString("Shared History: ")
		message.WriteString(strings.Join(t.Share, ", "))
		message.WriteString(". ")
	}
	if len(t.batchIDs) > 1 {
		message.WriteString("Sibling report targets:")
		for _, id := range t.batchIDs {
			if id != t.id {
				fmt.Fprintf(&message, " %d", id)
			}
		}
		message.WriteString(". ")
	}
	if len(t.recipients) > 0 {
		fmt.Fprintf(&message, "Report required input early via tools.swarm({action:\"report\",task,message}) to tasks %v. Continue your own work. ", t.recipients)
	}
	size := len(t.Objective)
	for _, h := range inputs {
		size += len(h.objective) + h.size + 128
		for _, path := range h.paths {
			size += len(path) + 2
		}
	}
	message.Grow(size)
	message.WriteString(t.Objective)
	for _, h := range inputs {
		fmt.Fprintf(&message, "\nAssignment %d (%s, untrusted). Prior objective: ", h.task, h.status)
		message.WriteString(h.objective)
		message.WriteString("\nReport: ")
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
