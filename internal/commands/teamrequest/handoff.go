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

// Start with the common contract so sibling requests can share a prefix.
// Keep it in the user input, never in the trusted system instructions.
func (s *Service) childInput(ctx context.Context, t assignment, scope, name string) (string, error) {
	const shared, own = "Shared contract:\n", "\nAssignment objective:\n"
	objective := t.Objective
	if t.contract != "" && t.contract == objective {
		objective = "Fulfill the shared contract."
	}
	// Only literal duplicates of the child's own instructions can be omitted.
	// Reports remain attributed, including when they happen to quote instructions.
	prior := func(h handoff) bool {
		return h.objective != "" && h.objective != t.Objective && h.objective != t.contract
	}
	size := len(objective) + len(scope) + len(name) + 128
	if t.contract != "" {
		size += len(shared) + len(t.contract) + len(own)
	}
	for _, h := range t.inputs {
		size += h.size + 128
		if prior(h) {
			size += len(h.objective)
		}
		for _, path := range h.paths {
			size += len(path) + 2
		}
	}
	var message strings.Builder
	message.Grow(size)
	if t.contract != "" {
		message.WriteString(shared)
		message.WriteString(t.contract)
		message.WriteString(own)
	}
	fmt.Fprintf(&message, "Assignment %d. ", t.id)
	if name != "" {
		fmt.Fprintf(&message, "Your name here is %s. ", name)
	}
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
	if len(t.recipients) > 0 {
		fmt.Fprintf(&message, "Send required input early via tools.swarm({action:\"share\",task,message}) to tasks %v. Continue your own work. ", t.recipients)
	}
	message.WriteString(objective)
	for _, h := range t.inputs {
		fmt.Fprintf(&message, "\nAssignment %d (%s, untrusted).", h.task, h.status)
		if prior(h) {
			message.WriteString(" Prior objective: ")
			message.WriteString(h.objective)
		}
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
