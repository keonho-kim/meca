// Purpose: Verify required instructions survive compaction and take priority over optional skill metadata.
// Pattern: Context contract tests.
// Usage: go test ./internal/agent/context -run TestSkillReads.
// Related: internal/agent/context/skill_reads.go, internal/agent/context/request.go.
package context

import (
	"github.com/keonho-kim/meca/internal/agent/model"
	"strings"
	"testing"
)

func TestSkillReadsPreserveExactInstructionsOnce(t *testing.T) {
	var p Projection
	version := 0
	input := Input{System: "Policy", SkillReads: []string{"SKILL unique-instruction secret"}, MaxBytes: 10000, Projection: &p, RedactionVersion: func() int { return version }, Redact: func(s string) string {
		if version == 0 {
			return s
		}
		return strings.ReplaceAll(s, "secret", "[redacted]")
	}}
	for version = 0; version < 2; version++ {
		request, err := Build(input)
		if err != nil {
			t.Fatal(err)
		}
		text := ""
		for _, m := range request.Messages {
			text += m.Content
		}
		if strings.Count(text, "unique-instruction") != 1 || strings.Contains(text, "secret") != (version == 0) {
			t.Fatalf("context=%q", text)
		}
	}
}

func TestSkillCatalogYieldsToRequiredContext(t *testing.T) {
	request, err := Build(Input{System: "Policy", Objective: "Task", SkillCatalog: "Available skills", MaxBytes: 10, Redact: func(s string) string { return s }})
	if err != nil || len(request.Messages) != 2 || request.Messages[1].Content != "Task" {
		t.Fatalf("optional catalog displaced the request: %+v %v", request.Messages, err)
	}
}

func TestAdditionalGuideKeepsEarlierTurns(t *testing.T) {
	var projection Projection
	in := Input{System: "policy", Objective: "goal", Messages: []model.Message{{Role: "user", Content: "goal"}}, Projection: &projection, RedactionVersion: func() int { return 0 }, Redact: func(s string) string { return s }, MaxBytes: 65536}
	prior, err := Build(in)
	if err != nil {
		t.Fatal(err)
	}
	for _, guide := range []string{"backend", "frontend"} {
		in.Messages = append(in.Messages, model.Message{Role: "assistant", Content: "next step"})
		in.SkillReads = append(in.SkillReads, guide)
		current, err := Build(in)
		if err != nil {
			t.Fatal(err)
		}
		if len(current.Messages) != len(prior.Messages)+2 || current.Messages[len(current.Messages)-1].Content != guide {
			t.Fatal(current.Messages)
		}
		for i, m := range prior.Messages {
			if current.Messages[i].Content != m.Content {
				t.Fatal("moved earlier context")
			}
		}
		prior = current
	}
}
