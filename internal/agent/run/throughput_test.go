// Purpose: Verify reported throughput excludes startup and completion delays under virtual time.
// Pattern: Generation lifecycle tests with virtual time.
// Usage: go test ./internal/agent/run -run TestThroughput.
// Related: internal/agent/record/throughput.go, internal/agent/run/usage.go.
package run

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/keonho-kim/meca/internal/agent/inference"
	modelapi "github.com/keonho-kim/meca/internal/agent/model"
	"github.com/keonho-kim/meca/internal/agent/modeltest"
	runrecord "github.com/keonho-kim/meca/internal/agent/record"
)

type throughputGenerator struct{ retry bool }

func (g throughputGenerator) Generate(_ context.Context, _ modelapi.Request, emit func(modelapi.Event) error) error {
	time.Sleep(2 * time.Second)
	if err := emit(modelapi.Event{Usage: &modelapi.TokenUsage{Input: 100, Output: 20}}); err != nil {
		return err
	}
	if g.retry {
		time.Sleep(5 * time.Second)
		if err := emit(modelapi.Event{Retry: &modelapi.Retry{Attempt: 2, MaxAttempts: 3}}); err != nil {
			return err
		}
	}
	time.Sleep(2 * time.Second)
	count := int64(60)
	if g.retry {
		count = 10
	}
	if err := emit(modelapi.Event{Delta: "answer", Done: true, Usage: &modelapi.TokenUsage{Input: 100, Output: count}}); err != nil {
		return err
	}
	time.Sleep(10 * time.Second) // Completion handling must not dilute the last measured snapshot.
	return nil
}

func TestThroughputMeasuredPerAttempt(t *testing.T) {
	for _, retry := range []bool{false, true} {
		synctest.Test(t, func(t *testing.T) {
			j := &journal{}
			r := fixture(&generator{}, &executor{}, j)
			r.Generator = throughputGenerator{retry: retry}
			var progress, final []runrecord.Throughput
			starts := 0
			_, err := r.Run(context.Background(), "hello", func(e runrecord.Event) error {
				if e.Kind == "generation_started" {
					starts++
				}
				if e.Usage != nil {
					sample := runrecord.Throughput{Output: e.Usage.Output, Duration: e.MeasuredDuration}
					if e.Kind == "usage_progress" {
						progress = append(progress, sample)
					}
					if e.Kind == "usage" {
						final = append(final, sample)
					}
				}
				return nil
			})
			if err != nil {
				t.Fatal(err)
			}
			first := runrecord.Throughput{Output: 20, Duration: 2 * time.Second}
			last := runrecord.Throughput{Output: 60, Duration: 4 * time.Second}
			wantFinal := []runrecord.Throughput{last}
			if retry {
				last = runrecord.Throughput{Output: 10, Duration: 2 * time.Second}
				wantFinal = []runrecord.Throughput{first, last}
			}
			if !slices.Equal(progress, []runrecord.Throughput{first, last}) || starts != 1 || !slices.Equal(final, wantFinal) {
				t.Fatalf("starts=%d progress=%v final=%v", starts, progress, final)
			}
			for _, event := range j.events {
				if event.MeasuredDuration != 0 {
					t.Fatal("transient throughput stored")
				}
				body, err := json.Marshal(event)
				if err != nil {
					t.Fatal(err)
				}
				if strings.Contains(string(body), "MeasuredDuration") {
					t.Fatal("throughput serialized")
				}
			}
		})
	}
}

func TestThroughputDuplicateUsageKeepsItsMeasuredInterval(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := fixture(&generator{}, &executor{}, &journal{})
		r.Generator = modeltest.Generator(func(_ context.Context, _ modelapi.Request, emit func(modelapi.Event) error) error {
			time.Sleep(2 * time.Second)
			if err := emit(modelapi.Event{Usage: &modelapi.TokenUsage{Input: 100, Output: 20, Cost: new(0.001)}}); err != nil {
				return err
			}
			time.Sleep(10 * time.Second)
			return emit(modelapi.Event{Delta: "answer", Done: true, Usage: &modelapi.TokenUsage{Input: 100, Output: 20, Cost: new(0.002)}})
		})
		var measured []time.Duration
		var summary *runrecord.Statistics
		_, err := r.Run(context.Background(), "hello", func(event runrecord.Event) error {
			if event.Usage != nil {
				measured = append(measured, event.MeasuredDuration)
			}
			if event.Statistics != nil {
				summary = event.Statistics
			}
			return nil
		})
		if err != nil || len(measured) != 3 {
			t.Fatalf("measurements=%v err=%v", measured, err)
		}
		for _, duration := range measured {
			if duration != 2*time.Second {
				t.Fatalf("unchanged token count was diluted by completion delay: %v", measured)
			}
		}
		if summary == nil || summary.GenerationMillis != 2000 || summary.ElapsedMillis != 12000 || summary.Usage.Cost == nil || *summary.Usage.Cost != 0.002 {
			t.Fatalf("duplicate final usage lost actual totals or final cost: %+v", summary)
		}
	})
}

func TestThroughputSeparatesFirstOutput(t *testing.T) {
	for _, delay := range []time.Duration{0, 4 * time.Second} {
		synctest.Test(t, func(t *testing.T) {
			j := &journal{}
			r := fixture(&generator{}, &executor{}, j)
			r.Generator = modeltest.Generator(func(_ context.Context, _ modelapi.Request, emit func(modelapi.Event) error) error {
				if err := emit(modelapi.Event{InputBudget: &modelapi.InputBudget{Window: 4096, InputTokens: 100, OutputTokens: 900}}); err != nil {
					return err
				}
				time.Sleep(delay)
				if err := emit(modelapi.Event{Delta: "a", Streaming: true, Usage: &modelapi.TokenUsage{Input: 100, Output: 10}}); err != nil {
					return err
				}
				time.Sleep(time.Second)
				return emit(modelapi.Event{Delta: "b", Done: true, Usage: &modelapi.TokenUsage{Input: 100, Output: 110}})
			})
			var end runrecord.Event
			_, err := r.Run(t.Context(), "hello", func(e runrecord.Event) error {
				if e.Kind == "usage" {
					end = e
				}
				return nil
			})
			if err != nil {
				t.Fatal(err)
			}
			if end.Activity == nil || end.Activity.Role != inference.Agent || end.Activity.Speed.Source != "received" || *end.Activity.Speed.Throughput.Rate() != 100 {
				t.Fatalf("speed=%+v", end.Activity)
			}
			g := end.Generation
			if g.FirstOutputMillis == nil || *g.FirstOutputMillis != delay.Milliseconds() || end.MeasuredDuration != delay+time.Second || g.Context.Input != 100 || g.Context.Source != "usage" || g.Context.Window != 4096 || g.Context.OutputBudget != 900 {
				t.Fatalf("generation=%+v duration=%s", g, end.MeasuredDuration)
			}
		})
	}
}
