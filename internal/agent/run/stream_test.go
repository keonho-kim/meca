// Purpose: Verify response bodies reach the UI before generation finishes without leaking native tool arguments.
// Pattern: Task streaming contract tests.
// Usage: go test ./internal/agent/run -run TestStreaming.
// Related: internal/agent/run/generate.go, internal/agent/tool/arguments.go.
package run

import (
	"context"
	"errors"
	"strings"
	"testing"

	modelapi "github.com/keonho-kim/meca/internal/agent/model"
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

func TestStreamingCancellationPreservesOnlyMaskedBody(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	j := &journal{}
	r := fixture(&generator{}, &executor{}, j)
	vault := &credentials.Vault{}
	vault.Remember("provider-secret")
	r.Redact, r.NewStreamMask = vault.Redact, vault.NewStreamMask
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
	r.Generator = boundaryModel(func(_ context.Context, _ modelapi.Request, emit func(modelapi.Event) error) error {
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
