// Purpose: Activate explicit user skills before the next model decision.
// Pattern: Request input and result handling.
// Usage: Initial input, steering and committed tool outcomes use the same reader and journal.
// Related: internal/skills/instruction/document.go, internal/agent/run/action_result.go, internal/agent/run/skill_retention.go.
package run

import (
	"context"
	"time"

	"github.com/keonho-kim/meca/internal/redaction"

	runrecord "github.com/keonho-kim/meca/internal/agent/record"
	diagcatalog "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	faults "github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/skills/instruction"
)

func skillReadMetadata(doc instruction.Document) *runrecord.SkillRead {
	return &runrecord.SkillRead{ID: doc.ID, Name: doc.Name, Source: doc.Source, Revision: doc.Revision}
}

func (s *execution) readMentions(ctx context.Context, text string) error {
	// Delegated input includes untrusted reports. User-selected skills arrive via SkillReads.
	if s.runner.Delegated {
		return nil
	}
	names := instruction.Mentions(text)
	if len(names) == 0 {
		return nil
	}
	for _, name := range names {
		var doc instruction.Document
		found := false
		for _, preloaded := range s.runner.SkillReads {
			if preloaded.Name == name || preloaded.ID == name {
				doc, found = preloaded, true
				break
			}
		}
		if !found {
			if s.runner.Skills == nil {
				return faults.Errorf(diagcatalog.RunSkillReaderIsUnavailableForExplicitMentions)
			}
			var err error
			doc, err = s.runner.Skills.Load(ctx, instruction.Selector{ID: name}, true)
			if err != nil {
				return faults.Errorf(diagcatalog.RunReadExplicitlyRequestedSkill, name, err)
			}
		}
		if d := s.runner.Delegation; d != nil {
			d.ForwardSkill(doc)
			continue
		}
		s.allowExplicitSkill(doc.ID)
		if err := s.saveSkillRead(ctx, doc); err != nil {
			return err
		}
	}
	return nil
}

func (s *execution) saveSkillRead(ctx context.Context, doc instruction.Document) error {
	g := &s.context.guidance
	if g.active(&doc) {
		return nil
	}
	body, err := doc.ModelContent()
	if err != nil {
		return err
	}
	body, err = redaction.RedactJSON(body, s.runner.Redact)
	if err != nil {
		return err
	}
	text, err := g.prepare(&doc, body)
	if err != nil {
		return err
	}
	event := runrecord.Event{Presentation: s.order.Next(), Kind: "skill_loaded", Skill: skillReadMetadata(doc), Text: "Read skill " + doc.Name, OccurredAt: time.Now().UTC().Format(time.RFC3339Nano), Output: body}
	if err := s.record(ctx, event); err != nil {
		return err
	}
	g.activate(&doc, text)
	event.Output = nil
	return s.emit(event)
}
