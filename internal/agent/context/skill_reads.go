// Purpose: Project active guides independently of the compactable conversation.
// Pattern: Pure context projection.
// Usage: Build receives one immutable instruction per active skill.
// Related: internal/agent/context/request.go, internal/agent/run/skills.go.
package context

import (
	"slices"

	modelapi "github.com/keonho-kim/meca/internal/agent/model"
)

func (p *Projection) appendSkillReads(input Input, messages []modelapi.Message) []modelapi.Message {
	// Projection is invalidated when the masking revision changes.
	if len(input.SkillReads) < len(p.skills) {
		clear(p.skills[len(input.SkillReads):])
		p.skills = p.skills[:len(input.SkillReads)]
	}
	p.skills = slices.Grow(p.skills, len(input.SkillReads)-len(p.skills))[:len(input.SkillReads)]
	for i, text := range input.SkillReads {
		if p.skills[i].source != text {
			p.skills[i] = summarySnapshot{source: text, text: input.Redact(text)}
		}
		messages = append(messages, modelapi.Message{Role: "user", Content: p.skills[i].text})
	}
	return messages
}
