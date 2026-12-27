// Purpose: Release provider-owned run resources after completion, interruption or journal failure.
// Pattern: Generator lifecycle contract tests.
// Usage: Run TestGeneratorScope with the scripted runner fixture.
// Related: internal/agent/run/run.go, internal/provider/httpclient/run_generator.go.
package run

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/keonho-kim/meca/internal/agent/channel"
	modelapi "github.com/keonho-kim/meca/internal/agent/model"
	"github.com/keonho-kim/meca/internal/agent/record"
)

type scopedGenerator struct {
	base              *generator
	created, released int
	active            bool
}

func (g *scopedGenerator) NewRunGenerator() (modelapi.Generator, func()) {
	g.created++
	g.active = true
	return g, func() { g.active = false; g.released++ }
}

func (g *scopedGenerator) Generate(ctx context.Context, request modelapi.Request, emit func(modelapi.Event) error) error {
	if !g.active {
		return fmt.Errorf("generation outside its request lifetime")
	}
	return g.base.Generate(ctx, request, emit)
}

func TestGeneratorScope(t *testing.T) {
	for _, outcome := range []string{"complete", "interrupt", "journal failure"} {
		t.Run(outcome, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			g := &scopedGenerator{base: &generator{replies: []string{"answer", "next answer"}}}
			j := &journal{}
			if outcome == "interrupt" {
				g.base.cancelAt, g.base.cancel = 1, cancel
			}
			if outcome == "journal failure" {
				j.failKind = "run_checkpoint"
			}
			r := fixture(g.base, &executor{}, j)
			r.Generator = g
			_, err := r.Run(ctx, "request", emit)
			if (err == nil) != (outcome == "complete") {
				t.Fatalf("outcome=%s err=%v", outcome, err)
			}
			if g.active || g.created != 1 || g.released != 1 {
				t.Fatal("request resources were released early, retained or released twice")
			}
			if outcome == "complete" {
				if _, err := r.Run(ctx, "second request", emit); err != nil || g.created != 2 || g.released != 2 {
					t.Fatalf("next request reused the previous scope: %v", err)
				}
			}
		})
	}
}

func TestGeneratorScopeSurvivesPublicAnswerBoundary(t *testing.T) {
	g := &scopedGenerator{base: &generator{replies: []string{"first public contribution", "final answer"}}}
	r := fixture(g.base, &executor{}, &journal{})
	r.Generator = g
	answers := 0
	r.Board = &channel.Client{Name: "Haruka"}
	r.RedactionVersion = func() int { return 0 }
	r.ContextObservations = func([]modelapi.Message) modelapi.WorkView {
		if answers == 0 {
			return modelapi.WorkView{Text: "Two active peers"}
		}
		return modelapi.WorkView{Text: "Other peer completed the tests"}
	}
	r.OnAnswer = func(_ context.Context, text string) (bool, error) {
		answers++
		if !g.active || text == "" {
			t.Fatal("private run resources closed at public answer")
		}
		return answers == 1, nil
	}
	result, err := r.Run(context.Background(), "contribute", emit)
	if err != nil || result.Text != "final answer" || answers != 2 || g.created != 1 || g.released != 1 {
		t.Fatalf("result=%+v answers=%d scopes=%d/%d error=%v", result, answers, g.created, g.released, err)
	}
	first, next := g.base.requests[0].Messages, g.base.requests[1].Messages
	if len(first) < 2 || strings.Contains(first[0].Content, "Haruka") || !strings.Contains(first[1].Content, "Haruka") {
		t.Fatal("private identity must follow shared system instructions")
	}
	if len(next) <= len(first) || next[len(next)-1].Content != "Other peer completed the tests" {
		t.Fatal("missing latest contribution on reconsideration")
	}
	for i, m := range first {
		if next[i].Role != m.Role || next[i].Content != m.Content {
			t.Fatalf("reconsideration changed an earlier decision at message %d", i)
		}
	}
}

type gatedGenerator struct {
	generator
	held bool
}

func (g *gatedGenerator) Prepare(_ context.Context, request modelapi.Request) (modelapi.PreparedGeneration, error) {
	if !g.held {
		return modelapi.PreparedGeneration{}, fmt.Errorf("prepared input before admission")
	}
	return modelapi.PreparedGeneration{Send: func(ctx context.Context, emit func(modelapi.Event) error) error {
		if !g.held {
			return fmt.Errorf("sent without a model permit")
		}
		return g.Generate(ctx, request, emit)
	}}, nil
}

func TestModelCapacityCoversPreparationButNotFinalAccounting(t *testing.T) {
	g := &gatedGenerator{generator: generator{replies: []string{"answer"}}}
	r := fixture(&g.generator, &executor{}, &journal{})
	r.Generator = g
	r.AcquireModel = func(context.Context) (func(), error) {
		if g.held {
			return nil, fmt.Errorf("reentered admission")
		}
		g.held = true
		return func() { g.held = false }, nil
	}
	finished := false
	result, err := r.Run(t.Context(), "request", func(e record.Event) error {
		if e.Kind == "generation_finished" || e.Kind == "usage" {
			finished = true
			if g.held {
				return fmt.Errorf("held a permit while delivering final usage")
			}
		}
		return nil
	})
	if err != nil || result.Text != "answer" || !finished || g.held {
		t.Fatal(result.Text, err, finished, g.held)
	}
}
