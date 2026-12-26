// Purpose: Verify per-call usage, retry accounting and original-value computation in evaluation.
// Pattern: Deterministic model-event contract tests.
// Usage: go test ./scripts/contexteval.
// Related: scripts/contexteval/evaluate.go, scripts/contexteval/fixture.go.
package main

import (
	"context"
	"testing"

	modelapi "github.com/keonho-kim/meca/internal/agent/model"
	toolapi "github.com/keonho-kim/meca/internal/agent/tool"
)

type evaluationGenerator struct {
	replies [][]modelapi.Event
}

func (g *evaluationGenerator) Generate(_ context.Context, _ modelapi.Request, emit func(modelapi.Event) error) error {
	reply := g.replies[0]
	g.replies = g.replies[1:]
	for _, event := range reply {
		if err := emit(event); err != nil {
			return err
		}
	}
	return nil
}

func (*evaluationGenerator) CompareTextTokens(context.Context, string, string, string) (int, int, error) {
	return 1000, 500, nil
}

func TestEvaluationSeparatesAnswerQualityFromMeasurementErrors(t *testing.T) {
	c := evalCase{name: "fixture", body: envelope("1"), question: "Return a JSON boolean.", expected: "true"}
	samples := []sample{}
	for _, reply := range []modelapi.Event{
		{Done: true, Delta: "true", Usage: &modelapi.TokenUsage{Input: 11, Output: 4}},
		{Done: true, Delta: "false", Usage: &modelapi.TokenUsage{Input: 11, Output: 4}},
		{Done: true, Delta: "true"},
	} {
		g := &evaluationGenerator{replies: [][]modelapi.Event{
			{{Done: true, Calls: []toolapi.Call{fixtureCall("calc")}, Usage: &modelapi.TokenUsage{Input: 10, Output: 3}}},
			{{Usage: &modelapi.TokenUsage{Input: 12, Output: 2}}, {Retry: &modelapi.Retry{}}, reply},
		}}
		samples = append(samples, evaluate(t.Context(), g, "fixture", c, false, ""))
	}
	if mismatches, failures := sampleOutcomes(samples); mismatches != 1 || failures != 1 || samples[1].Correct || samples[2].Error == "" {
		t.Fatalf("unexpected sample outcomes: %+v", samples)
	}
	if s := samples[0]; s.ToolCalls != 1 || s.ToolFailures != 0 || s.InputTokens != 33 || s.OutputTokens != 9 || len(s.Calls) != 3 || !s.Calls[1].Retried {
		t.Fatalf("lost usage from a retried attempt: %+v", s)
	}
}
