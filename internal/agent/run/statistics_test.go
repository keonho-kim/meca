// Purpose: Verify request summaries retain measured attempts, weighted generation time and independent request totals.
// Pattern: Runtime contract tests with virtual time.
// Usage: go test ./internal/agent/run -run TestRunStatistics.
// Related: internal/agent/usage/snapshot.go, internal/agent/run/usage.go, internal/agent/run/journal.go.
package run

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"
	"time"

	"github.com/keonho-kim/meca/internal/agent/inference"
	modelapi "github.com/keonho-kim/meca/internal/agent/model"
	runrecord "github.com/keonho-kim/meca/internal/agent/record"
	"github.com/keonho-kim/meca/internal/agent/usage"
)

type statisticsModel func(context.Context, modelapi.Request, func(modelapi.Event) error) error

func (g statisticsModel) Generate(ctx context.Context, request modelapi.Request, emit func(modelapi.Event) error) error {
	return g(ctx, request, emit)
}

func TestRunStatisticsAttemptsAndRequests(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		j := &journal{}
		r := fixture(&generator{}, &executor{}, j)
		r.Pricing = modelapi.Pricing{Provider: "openai", Model: "gpt-6.1-terra", Input: 1, Output: 5}
		r.Generator = statisticsModel(func(_ context.Context, _ modelapi.Request, emit func(modelapi.Event) error) error {
			for _, output := range []int64{2, 20} {
				time.Sleep(time.Second)
				if err := emit(modelapi.Event{Usage: &modelapi.TokenUsage{Input: 100, Output: output}}); err != nil {
					return err
				}
			}
			if err := emit(modelapi.Event{Retry: &modelapi.Retry{Attempt: 2, MaxAttempts: 3}}); err != nil {
				return err
			}
			time.Sleep(4 * time.Second)
			if err := emit(modelapi.Event{Delta: "answer", Done: true, Usage: &modelapi.TokenUsage{Input: 200, Output: 20}}); err != nil {
				return err
			}
			time.Sleep(10 * time.Second)
			return nil
		})
		var summaries []runrecord.Event
		for i := 0; i < 2; i++ {
			if i == 1 {
				r.Generator = throughputGenerator{}
			}
			_, err := r.Run(context.Background(), "hello", func(event runrecord.Event) error {
				if event.Statistics != nil {
					summaries = append(summaries, event)
				}
				return nil
			})
			if err != nil {
				t.Fatal(err)
			}
		}
		if len(summaries) != 2 {
			t.Fatalf("summaries: %+v", summaries)
		}
		for i, want := range []struct{ elapsed, generation, input, output int64 }{{16000, 6000, 300, 40}, {14000, 4000, 100, 60}} {
			event := summaries[i]
			if err := event.Check(); err != nil {
				t.Fatal(err)
			}
			got := event.Statistics
			if got.ElapsedMillis != want.elapsed || got.GenerationMillis != want.generation || got.Usage == nil || got.Usage.Input != want.input || got.Usage.Output != want.output {
				t.Fatalf("request %d: %+v usage=%+v", i, got, got.Usage)
			}
		}
		if u := summaries[0].Statistics.Usage; len(u.Costs) != 1 || !u.Estimated() || u.Cost == nil || *u.Cost != 0.0005 {
			t.Fatalf("retries or streaming snapshots incorrectly charged: %+v", u)
		}
		stored := 0
		for _, event := range j.events {
			if event.Statistics != nil {
				stored++
			}
		}
		if stored != 2 || summaries[0].RunID == summaries[1].RunID {
			t.Fatal("request summaries were duplicated or reused")
		}
	})
}

func TestRunStatisticsUsage(t *testing.T) {
	usage := &modelapi.TokenUsage{Input: 20, Output: 4}
	for _, tc := range []struct {
		name  string
		final *modelapi.TokenUsage
		err   error
	}{
		{"absent", nil, nil}, {"zero", &modelapi.TokenUsage{}, nil}, {"stream", usage, nil},
		{"cancel before counts", nil, context.Canceled}, {"cancel after counts", usage, context.Canceled},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				j := &journal{}
				r := fixture(&generator{}, &executor{}, j)
				r.Generator = statisticsModel(func(_ context.Context, _ modelapi.Request, send func(modelapi.Event) error) error {
					if tc.final != nil && tc.final.Output > 0 {
						if err := send(modelapi.Event{Usage: &modelapi.TokenUsage{Input: 20, Output: 2}}); err != nil {
							return err
						}
					}
					time.Sleep(time.Second)
					if err := send(modelapi.Event{Delta: "answer", Done: tc.err == nil, Usage: tc.final}); err != nil {
						return err
					}
					return tc.err
				})
				var first *modelapi.TokenUsage
				var summary *runrecord.Statistics
				emitted := 0
				var expected modelapi.TokenUsage
				if tc.final != nil {
					expected = *tc.final
					expected.Breakdown.InferenceCalls = 1
				}
				_, err := r.Run(t.Context(), "hello", func(e runrecord.Event) error {
					if e.Statistics != nil {
						summary = e.Statistics
					}
					if e.Kind == "usage_progress" && first == nil {
						first = e.Usage
					}
					if e.Kind == "usage" {
						emitted++
						if e.Usage == nil || tc.final == nil || !e.Usage.Equal(expected) {
							t.Fatalf("unexpected final usage: %+v", e.Usage)
						}
					}
					return nil
				})
				if !errors.Is(err, tc.err) || summary == nil {
					t.Fatalf("summary=%+v err=%v", summary, err)
				}
				stored := 0
				for _, e := range j.events {
					if e.Kind == "usage" {
						stored++
					}
				}
				if tc.final == nil {
					if first != nil || summary.Usage != nil || summary.GenerationMillis != 0 || stored != 0 || emitted != 0 {
						t.Fatal("usage invented without provider counts")
					}
					return
				}
				if stored != 1 || emitted != 1 || summary.Usage == nil || !summary.Usage.Equal(expected) || summary.GenerationMillis != 1000 {
					t.Fatalf("stored=%d emitted=%d summary=%+v", stored, emitted, summary)
				}
				if tc.final.Output > 0 && (first == nil || first.Output != 2) {
					t.Fatal("earlier usage snapshot was lost or mutated")
				}
			})
		})
	}
}

func TestRunStatisticsIncludesCompaction(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := fixture(&generator{}, &executor{}, &journal{})
		r.Generator = throughputGenerator{}
		s := execution{runner: r, limits: DefaultLimits(), emit: emit, statistics: usage.New(time.Now())}

		for _, role := range []inference.Role{inference.Agent, inference.Compaction} {
			if err := s.generate(context.Background(), modelapi.Request{}, role, nil, func(modelapi.Event) error { return nil }); err != nil {
				t.Fatal(err)
			}
		}
		got := s.statistics.Snapshot(true)
		if got.ElapsedMillis != 28000 || got.GenerationMillis != 8000 || got.Usage == nil || got.Usage.Input != 200 || got.Usage.Output != 120 || got.Usage.Breakdown.CompactCalls != 1 {
			t.Fatalf("compaction usage omitted: %+v", got)
		}
	})
}
