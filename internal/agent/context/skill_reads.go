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
	through, step := 0, 0
	size := 0
	for i, text := range input.SkillReads {
		g := &p.skills[i]
		if g.source != text {
			*g = guideSnapshot{source: text, text: input.Redact(text), at: len(input.Messages)}
		} else if g.at > p.UnchangedMessages {
			g.at = len(input.Messages)
		}
		g.at = max(through, g.at)
		through = g.at
		pos := prefix + through + i
		for step < len(p.updates) && p.updates[step].at < through {
			step++
		}
		pos += step
		if input.Observations != "" && p.workThrough < through {
			pos++
		}
		m := modelapi.Message{Role: "user", Content: g.text}
		messages = slices.Insert(messages, pos, m)
		size += m.ContextBytes()
	}
	return messages, size
}
