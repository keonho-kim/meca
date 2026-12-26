// Purpose: Verify token-triggered compaction publishes summary-only memory and never replaces valid memory on failure.
// Pattern: Compaction behavior tests.
// Usage: go test ./internal/agent/compact.
// Related: internal/agent/compact/controller.go, internal/agent/compact/context.go.
package compact

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/keonho-kim/meca/internal/agent/media"
	modelapi "github.com/keonho-kim/meca/internal/agent/model"
	"github.com/keonho-kim/meca/internal/agent/prompt"
)

type repository struct {
	memory    Memory
	mark      Watermark
	records   []Record
	installed int
	keepBytes int
}

func (*repository) AddContextTokens(context.Context, string, TokenCount) error { return nil }
func (r *repository) Memory(context.Context, string) (Memory, error)           { return r.memory, nil }
func (r *repository) MemoryWatermark(context.Context, string, int64) (Watermark, error) {
	return r.mark, nil
}
func (r *repository) CompactionBoundary(_ context.Context, _ string, through int64, keepBytes int) (int64, error) {
	r.keepBytes = keepBytes
	return through, nil
}
func (r *repository) MemoryRecords(_ context.Context, _ string, after, through int64) ([]Record, int64, error) {
	var out []Record
	for _, record := range r.records {
		if record.Sequence > after && record.Sequence <= through {
			out = append(out, record)
		}
	}
	return out, through, nil
}
func (r *repository) InstallMemory(_ context.Context, _ string, expected int, next Memory) error {
	if expected != r.memory.Revision {
		return fmt.Errorf("stale")
	}
	r.memory = next
	r.installed++
	return nil
}
func summary() string { return "Preserve task state and source references." }
func TestThresholdPublishesSummaryOnly(t *testing.T) {
	repo := &repository{mark: Watermark{Tokens: 104857, Usage: 10, Timeline: 2}, records: []Record{{Sequence: 1, Role: "user", Text: "goal"}, {Sequence: 2, Role: "outcome", Text: "edit_file tool_succeeded src/auth.go"}}}
	controller := Controller{Repository: repo, Session: "s", Model: "m", Prompt: prompt.Defaults().Compaction, Settings: Defaults(), Redact: func(s string) string { return s }}
	calls := 0
	starts := 0
	started := func(modelapi.ContextMeasurement) error { starts++; return nil }
	generate := func(_ context.Context, r modelapi.Request, emit func(modelapi.Event) error) error {
		calls++
		if len(r.Messages) != 2 {
			t.Fatal("invalid compaction context")
		}
		if err := emit(modelapi.Event{Delta: summary()}); err != nil {
			return err
		}
		return emit(modelapi.Event{Done: true})
	}
	changed, err := controller.Refresh(context.Background(), modelapi.InputBudget{}, started, generate)
	if err != nil || changed || calls != 0 || starts != 0 {
		t.Fatalf("early trigger: %v %v", changed, err)
	}
	repo.mark.Tokens = 104858
	changed, err = controller.Refresh(context.Background(), modelapi.InputBudget{}, started, generate)
	if err != nil || !changed || repo.installed != 1 || starts != 1 {
		t.Fatalf("trigger: %v %v", changed, err)
	}
	body, marshalErr := json.Marshal(repo.memory)
	if marshalErr != nil || strings.Contains(string(body), "Ledger") || strings.Contains(string(body), "src/auth.go") {
		t.Fatalf("execution ledger persisted in memory: %s %v", body, marshalErr)
	}
	memory, through := controller.Context()
	if through != repo.memory.Through {
		t.Fatal("compaction boundary lost")
	}
	if memory != summary() {
		t.Fatalf("unexpected compacted context: %s", memory)
	}
}
func TestEmptySummaryPreservesPreviousMemory(t *testing.T) {
	repo := &repository{memory: Memory{Revision: 1, Markdown: summary()}, mark: Watermark{Tokens: 245760, Usage: 2, Timeline: 1}, records: []Record{{Sequence: 1, Role: "user", Text: "goal"}}}
	controller := Controller{Repository: repo, Session: "s", Model: "m", Prompt: prompt.Defaults().Compaction, Settings: Defaults(), Redact: func(s string) string { return s }}
	_, err := controller.Refresh(context.Background(), modelapi.InputBudget{}, nil, func(_ context.Context, _ modelapi.Request, emit func(modelapi.Event) error) error {
		if err := emit(modelapi.Event{Delta: "   \n"}); err != nil {
			return err
		}
		return emit(modelapi.Event{Done: true})
	})
	if err == nil || repo.installed != 0 || repo.memory.Revision != 1 {
		t.Fatal("empty summary replaced the evidence memory")
	}
}

func TestCancellationDoesNotAdvanceMemoryWatermark(t *testing.T) {
	repo := &repository{mark: Watermark{Tokens: 245760, Usage: 2, Timeline: 1}, records: []Record{{Sequence: 1, Role: "user", Text: "goal"}}}
	controller := Controller{Repository: repo, Session: "s", Model: "m", Prompt: prompt.Defaults().Compaction, Settings: Defaults(), Redact: func(s string) string { return s }}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	_, err := controller.Refresh(ctx, modelapi.InputBudget{}, nil, func(ctx context.Context, _ modelapi.Request, _ func(modelapi.Event) error) error {
		cancel()
		return ctx.Err()
	})
	if err == nil || repo.installed != 0 || repo.memory.UsageThrough != 0 || repo.memory.Through != 0 {
		t.Fatal("cancelled compaction advanced source or token watermark")
	}
}

func TestThresholdCollectsSourceRecordsOnce(t *testing.T) {
	repo := &repository{mark: Watermark{Tokens: 245760, Usage: 2, Timeline: 2}, records: []Record{{Sequence: 1, Role: "user", Text: "first instruction"}, {Sequence: 2, Role: "assistant", Text: "second observation"}}}
	c := Controller{Repository: repo, Session: "s", Model: "m", Prompt: prompt.Defaults().Compaction, Settings: Defaults(), Redact: func(s string) string { return s }}
	calls := 0
	changed, err := c.Refresh(context.Background(), modelapi.InputBudget{}, nil, func(_ context.Context, r modelapi.Request, emit func(modelapi.Event) error) error {
		calls++
		if !strings.Contains(r.Messages[1].Content, "first instruction") || !strings.Contains(r.Messages[1].Content, "second observation") {
			t.Fatal("source missing from batch")
		}
		return emit(modelapi.Event{Delta: summary(), Done: true})
	})
	if err != nil || !changed || calls != 1 {
		t.Fatalf("changed=%v calls=%d err=%v", changed, calls, err)
	}
}

func TestSummaryFormattingIsGuidanceOnly(t *testing.T) {
	for _, text := range []string{
		"The requested change is implemented. Tests are pending.",
		"## Continuation\nRun tests.\n## Requests\nFix the parser.",
		"- Changed a.go\n- Pending: verify behavior",
		"### 작업 내역\n1. a.go 수정\n2. 검증 필요",
		"```markdown\nSummary in a fence.\n```",
	} {
		t.Run(text, func(t *testing.T) {
			repo := &repository{memory: Memory{Revision: 1, Markdown: summary()}, mark: Watermark{Tokens: 245760, Usage: 2, Timeline: 1}, records: []Record{{Sequence: 1, Role: "user", Text: "fix parser"}}}
			c := Controller{Repository: repo, Session: "s", Model: "m", Prompt: prompt.Defaults().Compaction, Settings: Defaults(), Redact: func(s string) string { return s }}
			changed, err := c.Refresh(context.Background(), modelapi.InputBudget{}, nil, func(_ context.Context, _ modelapi.Request, emit func(modelapi.Event) error) error {
				return emit(modelapi.Event{Delta: text, Done: true})
			})
			if err != nil || !changed || repo.installed != 1 || repo.memory.Markdown != text {
				t.Fatalf("format rejected or rewritten: changed=%t err=%v", changed, err)
			}
		})
	}
}

func TestCapacityRecoveryKeepsFixedAutomaticThreshold(t *testing.T) {
	repo := &repository{mark: Watermark{Timeline: 1, Tokens: 6000}, records: []Record{{Sequence: 1, Role: "user", Text: "continue reading"}}}
	c := Controller{Session: "test", Model: "fixture", ContextWindow: 16000, Repository: repo, Prompt: prompt.Defaults().Compaction, Settings: Defaults(), Redact: func(s string) string { return s }}
	generate := func(_ context.Context, _ modelapi.Request, emit func(modelapi.Event) error) error {
		return emit(modelapi.Event{Done: true, Delta: "Continue with the current page."})
	}
	changed, err := c.Compact(t.Context(), modelapi.ContextLimitError{Capacity: 14000, RequestedOutput: 8000}, nil, generate)
	if err != nil || !changed || repo.keepBytes != 9000 {
		t.Fatalf("recovery changed=%v retained bytes=%d: %v", changed, repo.keepBytes, err)
	}
	repo.mark = Watermark{Timeline: 2, Tokens: 5599}
	repo.records = append(repo.records, Record{Sequence: 2, Role: "user", Text: "next page"})
	changed, err = c.Refresh(t.Context(), modelapi.InputBudget{}, nil, generate)
	if err != nil || changed {
		t.Fatalf("compressed before input budget was reached: %v", err)
	}
	repo.mark.Tokens++
	changed, err = c.Refresh(t.Context(), modelapi.InputBudget{}, nil, generate)
	if err != nil || !changed || repo.keepBytes != 10500 {
		t.Fatalf("40 percent threshold changed=%v retained bytes=%d: %v", changed, repo.keepBytes, err)
	}
}

type projectedHistory struct{ *repository }

func (projectedHistory) CompactionSpan(context.Context, string, int64, int64) (int, error) {
	return 1, nil
}

func TestProjectedContextTriggersAtOwnWindow(t *testing.T) {
	for _, size := range []struct{ window, trigger int }{{1_000_000, 400_000}, {1 << 20, 419_431}} {
		repo := &repository{mark: Watermark{Timeline: 1}, records: []Record{{Sequence: 1, Role: "outcome", Text: "done"}}}
		c := Controller{Repository: repo, Model: "m", Prompt: prompt.Defaults().Compaction, Settings: Defaults(), Redact: func(s string) string { return s }, ContextWindow: size.window}
		generate := func(_ context.Context, _ modelapi.Request, emit func(modelapi.Event) error) error {
			return emit(modelapi.Event{Delta: summary(), Done: true})
		}
		c.ProjectedInput = int64(size.trigger - 1)
		if changed, err := c.Refresh(t.Context(), modelapi.InputBudget{}, nil, generate); err != nil || changed {
			t.Fatal("early summary", err)
		}
		c.ProjectedInput++
		if changed, err := c.Refresh(t.Context(), modelapi.InputBudget{}, nil, generate); err != nil || !changed {
			t.Fatal("summary deferred at threshold", err)
		}
	}
}

func TestMultimodalProjectionUsesMeasuredOccupancy(t *testing.T) {
	img, err := media.New("example.png", "image/png", "png", 32, 32, []byte("fixture"))
	if err != nil {
		t.Fatal(err)
	}
	input := []modelapi.Message{{Role: "user", Images: []media.Image{img}, Content: "describe"}}
	var o Occupancy
	size := int64(input[0].ContextBytes())
	o.Observe(input, size, 310)
	if got := o.Estimate(input, size+6); got <= 310 || got > 320 {
		t.Fatal(got)
	}
	input[0].Images = nil
	if o.Estimate(input, 8) != 0 {
		t.Fatal("reused measurement after attachment changed")
	}
}

func TestCompactionUsesVisibleHistory(t *testing.T) {
	for _, local := range []bool{true, false} {
		repo := projectedHistory{&repository{mark: Watermark{Tokens: 230000, Timeline: 1, Usage: 3}, records: []Record{{Sequence: 1, Role: "outcome", Text: "created result.txt r7"}}}}
		c := Controller{Repository: repo, Settings: Defaults(), Prompt: prompt.Defaults().Compaction, Redact: func(s string) string { return s }}
		c.ProjectedSpan = func(count int) (int64, bool) {
			if local {
				return 16000, true
			}
			return 24, true
		}
		calls := 0
		for range 2 {
			_, err := c.Refresh(t.Context(), modelapi.InputBudget{}, nil, func(_ context.Context, _ modelapi.Request, emit func(modelapi.Event) error) error {
				calls++
				return emit(modelapi.Event{Delta: summary(), Done: true})
			})
			if err != nil {
				t.Fatal(err)
			}
		}
		if local {
			if calls != 0 || repo.installed != 1 || !strings.Contains(repo.memory.Markdown, "result.txt r7") {
				t.Fatalf("lost local evidence: %v calls, %v", calls, repo.memory)
			}
		} else if calls != 1 || repo.installed != 0 {
			t.Fatalf("expanded memo installed or billed twice: calls=%d commits=%d", calls, repo.installed)
		}
	}
}

func TestColdContextEstimatesVisibleContent(t *testing.T) {
	c := Controller{ContextWindow: 30_000}
	const large = 36_000
	input := []modelapi.Message{{Role: "assistant", Content: "receipt", ReasoningState: make([]byte, large)}}
	if c.Estimate(input, int64(input[0].ContextBytes())) != 0 {
		t.Fatal("opaque provider state triggered compaction")
	}
	input[0] = modelapi.Message{Role: "assistant", Content: strings.Repeat("x", large)}
	if estimate := c.Estimate(input, int64(input[0].ContextBytes())); estimate != 12_000 {
		t.Fatal(estimate)
	}
}
