// Purpose: Project active guides independently of the compactable conversation.
// Pattern: Pure context projection.
// Usage: Build receives one immutable instruction per active skill.
// Related: internal/agent/context/request.go, internal/agent/run/skills.go.
package context

import (
	"slices"

	modelapi "github.com/keonho-kim/meca/internal/agent/model"
)

type guideSnapshot struct {
	source, text string
	at           int
}

func (p *Projection) appendSkillReads(input Input, messages []modelapi.Message, prefix int) ([]modelapi.Message, int) {
	n := len(input.SkillReads)
	if n < len(p.skills) {
		clear(p.skills[n:])
		p.skills = p.skills[:n]
	}
	p.skills = slices.Grow(p.skills, n-len(p.skills))[:n]
	through := 0
	size := 0
	for i, text := range input.SkillReads {
		g := &p.skills[i]
		if g.source != text {
			*g = guideSnapshot{source: text, text: input.Redact(text), at: len(input.Messages) - p.omitted}
		} else if g.at > p.UnchangedMessages {
			g.at = len(input.Messages) - p.omitted
		}
		g.at = max(through, g.at)
		through = g.at
		size += len(g.text)
	}
	// Merge in reverse decision order. Each span moves at most once,
	// including when multiple guides arrived at the same decision.
	end, step := len(messages), len(p.updates)
	messages = slices.Grow(messages, n)[:end+n]
	for i := n - 1; i >= 0; i-- {
		g := p.skills[i]
		for step > 0 && p.updates[step-1].at >= g.at {
			step--
		}
		pos := prefix + g.at + step
		if input.Observations.Text != "" && p.workThrough < g.at {
			pos++
		}
		copy(messages[pos+i+1:], messages[pos:end])
		messages[pos+i] = modelapi.Message{Role: "user", Content: g.text}
		end = pos
	}
	return messages, size
}
