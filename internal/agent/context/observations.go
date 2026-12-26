// Purpose: Keep bounded decision-local Team updates outside the permanent journal.
// Pattern: Execution-owned bounded immutable projection.
// Usage: Build invalidates this view with the same credential revision barrier as other context.
// Related: internal/agent/context/projection.go, internal/agent/team/work_context.go.
package context

import (
	"slices"

	"github.com/keonho-kim/meca/internal/agent/model"
)

const workBudget = 256 << 10

type workStep struct {
	at   int
	text string
}

// Changes stay at the decision where they were observed. The current
// snapshot is authoritative. All prior steps are disposable under pressure.
func (p *Projection) appendWork(input Input, messages []model.Message, prefix, available int) ([]model.Message, int) {
	if input.Observations == "" {
		p.ReleaseObservations()
		return messages, 0
	}
	end := len(messages) - prefix
	changed := input.Observations != p.work.source
	// Never pin through a changed boundary, an unfinished pair or a new request.
	reusable := input.TeamUpdates && p.workThrough <= p.UnchangedMessages && p.workThrough <= len(input.Messages)
	if !reusable || (changed && p.workThrough == end) {
		p.dropSteps()
	}
	if changed || p.workThrough > p.UnchangedMessages {
		if reusable && p.work.text != "" && p.workThrough > 0 && p.workThrough < end {
			p.updates = append(p.updates, workStep{p.workThrough, p.work.text})
			p.updateBytes += len(p.work.text)
		}
		p.workThrough = end
	}
	text := p.observations(input)
	if p.updateBytes+len(text) > min(workBudget, available) {
		p.dropSteps()
	}
	// Move each interval once. A frozen step may reuse its verified wire
	// encoding. Only the current observation can change in place.
	n := len(p.updates) + 1
	messages = slices.Grow(messages, n)[:len(messages)+n]
	for i := n - 1; i >= 0; i-- {
		step := workStep{p.workThrough, text}
		if i < len(p.updates) {
			step = p.updates[i]
		}
		left := prefix + step.at
		copy(messages[left+i+1:], messages[left:prefix+end])
		messages[left+i] = model.Message{Role: "user", Content: step.text, TransientObservation: i == len(p.updates)}
		end = step.at
	}
	return messages, p.updateBytes + len(text)
}

func (p *Projection) observations(input Input) string {
	if p.work.text != "" && p.work.source == input.Observations {
		return p.work.text
	}
	text := input.Redact(input.Observations)
	p.work = summarySnapshot{}
	if len(text) <= workBudget {
		p.work = summarySnapshot{source: input.Observations, text: text}
	}
	return text
}

// ReleaseObservations discards the last derived view before a team worker waits.
func (p *Projection) ReleaseObservations() {
	p.work = summarySnapshot{}
	p.workThrough = 0
	p.dropSteps()
}

func (p *Projection) dropSteps() {
	p.updates = nil
	p.updateBytes = 0
}
