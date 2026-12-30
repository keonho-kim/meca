// Purpose: Verify response bodies reach the UI before generation finishes without leaking native tool arguments.
// Pattern: Task streaming contract tests.
// Usage: go test ./internal/agent/run -run 'TestStreaming|TestHiddenThinking'.
// Related: internal/agent/run/generate.go, internal/agent/tool/arguments.go.
package run

import (
	"context"
	"errors"
	"strings"
	"testing"

	modelapi "github.com/keonho-kim/meca/internal/agent/model"
	"github.com/keonho-kim/meca/internal/agent/modeltest"
	runrecord "github.com/keonho-kim/meca/internal/agent/record"
	"github.com/keonho-kim/meca/internal/config/credentials"
)

type chunkGenerator struct {
	chunks []string
	after  func(int)
	cancel context.CancelFunc
}

func (g *chunkGenerator) Generate(ctx context.Context, r modelapi.Request, emit func(modelapi.Event) error) error {
	for i, chunk := range g.chunks {
		if err := emit(modelapi.Event{Delta: chunk, Streaming: true}); err != nil {
			return err
		}
		if g.after != nil {
			g.after(i)
		}
	}
	if g.cancel != nil {
		g.cancel()
		return ctx.Err()
	}
	return emit(modelapi.Event{Done: true, Streaming: true})
}

func TestStreamingAnswerArrivesBeforeDone(t *testing.T) {
	r := fixture(&generator{}, &executor{}, &journal{})
	var partial string
	g := &chunkGenerator{chunks: []string{"H", "el", "lo", " world"}}
	g.after = func(i int) {
		if i == 0 && partial != "H" {
			t.Fatalf("first response delta not delivered: %q", partial)
		}
		if i == 1 && partial != "Hel" {
			t.Fatalf("body not delivered during generation: %q", partial)
		}
		if i == 2 && partial != "Hello" {
			t.Fatalf("body not progressive: %q", partial)
		}
	}
	r.Generator = g
	result, err := r.Run(context.Background(), "hello", func(event runrecord.Event) error {
		if event.Kind == "stream" {
			partial = event.Text
		}
		return nil
	})
	if err != nil || result.Status != runrecord.Answered || result.Text != "Hello world" || partial != "Hello world" {
		t.Fatalf("answer: %+v %q %v", result, partial, err)
	}
}

func protectedStream(t *testing.T) (Runner, *journal) {
	t.Helper()
	j := &journal{}
	r := fixture(nil, &executor{}, j)
	vault := &credentials.Vault{}
	if err := vault.Remember("provider-secret"); err != nil {
		t.Fatal(err)
	}
	r.Redact, r.NewStreamMask = vault.Redact, vault.NewStreamMask
	return r, j
}

func TestStreamingCancellationPreservesOnlyMaskedBody(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	r, j := protectedStream(t)
	r.Generator = &chunkGenerator{chunks: []string{"hello provider-", "secret"}, cancel: cancel}
	var partial string
	_, err := r.Run(ctx, "hello", func(event runrecord.Event) error {
		if event.Kind == "stream" {
			partial = event.Text
			if strings.Contains(partial, "provider-") || strings.Contains(partial, "DONE") {
				t.Fatalf("unsafe partial: %q", partial)
			}
		}
		return nil
	})
	if err == nil || partial != "hello [redacted]" {
		t.Fatalf("partial=%q err=%v", partial, err)
	}
	last := j.messages[len(j.messages)-1]
	if last.Role != "assistant" || last.Content != partial || !last.Incomplete {
		t.Fatalf("interrupted body not preserved: %+v", last)
	}
}

func TestStreamingOutputLimitKeepsOnePartialReply(t *testing.T) {
	j := &journal{}
	r := fixture(&generator{}, &executor{}, j)
	r.Limits = DefaultLimits()
	limit := &modelapi.OutputLimitError{Reason: "output token limit"}
	calls := 0
	r.Generator = modeltest.Generator(func(_ context.Context, _ modelapi.Request, emit func(modelapi.Event) error) error {
		calls++
		if err := emit(modelapi.Event{Thinking: "reasoning", Delta: "partial", Streaming: true}); err != nil {
			return err
		}
		return limit
	})
	result, err := r.Run(t.Context(), "answer", emit)
	if !errors.Is(err, limit) || result.Status != runrecord.Stopped || calls != 1 {
		t.Fatalf("calls=%d result=%s error=%v", calls, result.Status, err)
	}
	if len(j.messages) != 2 || !j.messages[1].Incomplete || j.messages[1].Content != "partial" {
		t.Fatalf("partial reply was lost or recorded multiple times: %+v", j.messages)
	}
}

func TestHiddenThinkingKeepsSanitizedTraceUsageAndCancellation(t *testing.T) {
	for _, interrupted := range []bool{false, true} {
		t.Run(map[bool]string{false: "completed", true: "interrupted"}[interrupted], func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			r, j := protectedStream(t)
			r.HideThinking = true
			r.Generator = modeltest.Generator(func(_ context.Context, _ modelapi.Request, emit func(modelapi.Event) error) error {
				for _, text := range []string{"Private provider-", "secret reasoning"} {
					if err := emit(modelapi.Event{Thinking: text, Streaming: true}); err != nil {
						return err
					}
				}
				if err := emit(modelapi.Event{Usage: &modelapi.TokenUsage{Input: 10, Output: 20}}); err != nil {
					return err
				}
				if interrupted {
					cancel()
					return ctx.Err()
				}
				return emit(modelapi.Event{Delta: "Done", Streaming: true, Done: true})
			})
			_, err := r.Run(ctx, "Inspect the service", func(event runrecord.Event) error {
				if event.Kind == "thinking" || event.Thinking != "" {
					t.Error("hidden thinking reached presentation")
				}
				return nil
			})
			if (err != nil) != interrupted {
				t.Fatal("unexpected completion state", err)
			}
			trace, usage := false, false
			for _, event := range j.events {
				if event.Kind == "thinking" {
					trace = strings.Contains(event.Thinking, "[redacted]") && !strings.Contains(event.Thinking, "provider-secret")
				}
				if event.Kind == "usage" && event.Usage != nil {
					usage = event.Usage.Output == 20
				}
			}
			if !trace || !usage {
				t.Fatal("private trace or reported reasoning-inclusive output was lost", trace, usage)
			}
		})
	}
}
