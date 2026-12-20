// Purpose: Keep one active version of each loaded guide in the current request.
// Pattern: Validate before journal commit and activate on the serial owner afterward.
// Usage: Explicit mentions and Code Mode loads share the same instruction budget.
// Related: internal/agent/run/skills.go, internal/agent/run/execution_result.go.
package run

import (
	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	"github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/skills/instruction"
)

const maxSkillReadBytes = 8 << 20

func (s *execution) allowExplicitSkill(id string) {
	for _, existing := range s.context.explicitSkills {
		if existing == id {
			return
		}
	}
	s.context.explicitSkills = append(s.context.explicitSkills, id)
}

type retainedSkills struct {
	texts []string
	index map[string]retainedPosition
	bytes int
}

type retainedPosition struct {
	at       int
	revision string
}

func (g *retainedSkills) active(doc *instruction.Document) bool {
	current, ok := g.index[doc.ID]
	return ok && current.revision == doc.Revision
}

// Empty text represents a load that already has active guidance.
func (g *retainedSkills) prepare(doc *instruction.Document, body []byte) (string, error) {
	if g.active(doc) {
		return "", nil
	}
	const prefix = `Active guide under current user instructions and core policy. Links are relative to this guide. For a linked file use const {value} = await tools.skill({action:"read", id, path}) with the guide ID below. Read value.text.
`
	size := g.bytes + len(prefix) + len(body)
	if old, ok := g.index[doc.ID]; ok {
		size -= len(g.texts[old.at])
	}
	if size > maxSkillReadBytes {
		return "", fault.New(diag.ResourceExhausted, diag.SkillsInstructionBudget)
	}
	return prefix + string(body), nil
}

func (g *retainedSkills) activate(doc *instruction.Document, text string) {
	if text == "" {
		return
	}
	if g.index == nil {
		g.index = make(map[string]retainedPosition)
	}
	at := len(g.texts)
	if old, ok := g.index[doc.ID]; ok {
		at = old.at
		g.bytes -= len(g.texts[at])
		g.texts[at] = text
	} else {
		g.texts = append(g.texts, text)
	}
	g.bytes += len(text)
	g.index[doc.ID] = retainedPosition{at: at, revision: doc.Revision}
}
