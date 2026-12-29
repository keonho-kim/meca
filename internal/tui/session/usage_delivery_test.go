// Purpose: Verify generation telemetry, coalescing and completion boundaries.
// Pattern: Feature-level behavior tests.
// Usage: go test ./internal/tui/session.
// Related: internal/tui/session/delivery.go, internal/tui/session/request_delivery.go, internal/tui/session/tokens.go.
package session

import (
	"context"
	"testing"

	modelapi "github.com/keonho-kim/meca/internal/agent/model"
	runrecord "github.com/keonho-kim/meca/internal/agent/record"
)

func TestUsageDeliveryCoalescesWithoutBreakingText(t *testing.T) {
	for _, team := range []bool{false, true} {
		d := requestDelivery{team: team}
		queue := make(chan notice, 64)
		ctx := context.Background()
		for i := range 20 {
			if err := d.stream(ctx, queue, runrecord.Event{Kind: "stream", Agent: "Hana", Text: string(rune('a' + i))}); err != nil {
				t.Fatal(err)
			}
			e := runrecord.Event{Kind: "usage_progress", Agent: "Hana", Usage: &modelapi.TokenUsage{Output: int64(i)}}
			if err := d.post(ctx, queue, notice{Event: &e}); err != nil {
				t.Fatal(err)
			}
		}
		if len(queue) != 2 {
			t.Fatalf("team=%v: retained %d notices instead of two latest snapshots", team, len(queue))
		}
		for range 2 {
			e := (<-queue).Stream.take()
			if e == nil || e.Kind == "stream" && e.Text != "t" || e.Kind == "usage_progress" && e.Usage.Output != 19 {
				t.Fatal("latest text or measurement lost", e)
			}
		}
		first := runrecord.Event{Kind: "usage_progress", Usage: &modelapi.TokenUsage{Output: 20}}
		final := runrecord.Event{Kind: "usage", Usage: &modelapi.TokenUsage{Output: 20}}
		d.post(ctx, queue, notice{Event: &first})
		d.post(ctx, queue, notice{Event: &final})
		first.Usage = &modelapi.TokenUsage{Output: 1}
		d.post(ctx, queue, notice{Event: &first})
		if (<-queue).Stream.take().Usage.Output != 20 || (<-queue).Event.Kind != "usage" || (<-queue).Stream.take().Usage.Output != 1 {
			t.Fatal("measurements crossed a final usage boundary")
		}
	}
}

func TestToolInputActivityIsTransientAndPerAgent(t *testing.T) {
	a := screenFixture(t)
	a.work.state = workerAgent
	for _, peer := range []string{"one", "two"} {
		a.receiveRuntime(&runrecord.Event{Kind: "tool_input_started", Agent: peer})
	}
	a.receiveRuntime(&runrecord.Event{Kind: "usage", Agent: "one"})
	if !a.activity().PreparingTool || a.work.indicatorTicks == nil {
		t.Fatal("peer stopped an active tool input")
	}
	a.receiveRuntime(&runrecord.Event{Kind: "generation_finished", Agent: "two"})
	if a.work.indicatorTicks != nil || a.activity().PreparingTool || len(a.chat.output.Blocks) > 0 {
		t.Fatal("tool input escaped the generation")
	}
}

func TestGenerationCompactionDisplayStops(t *testing.T) {
	a := screenFixture(t)
	defer a.resetIndicators()
	a.receiveRuntime(&runrecord.Event{Kind: "compaction_started"})
	if !a.activity().Compressing {
		t.Fatal("compression did not start")
	}
	a.receiveRuntime(&runrecord.Event{Kind: "compaction_finished"})
	if a.activity().Compressing {
		t.Fatal("compression display retained after completion")
	}
}

func TestPeerPhaseRetirement(t *testing.T) {
	a := screenFixture(t)
	defer a.resetIndicators()
	a.work.state = workerAgent
	for _, peer := range []string{"Hana", "Ren"} {
		a.receiveRuntime(&runrecord.Event{Kind: "compaction_started", Agent: peer})
	}
	a.receiveRuntime(&runrecord.Event{Kind: "compaction_finished", Agent: "Hana"})
	if !a.activity().Compressing {
		t.Fatal("remaining peer lost its phase")
	}
	a.receiveRuntime(&runrecord.Event{Kind: "tool_input_started", Agent: "Ren"})
	a.receiveRuntime(&runrecord.Event{Kind: "compaction_finished", Agent: "Ren"})
	if !a.activity().PreparingTool || a.activity().Compressing {
		t.Fatal("late completion changed the new phase")
	}
	a.receiveRuntime(&runrecord.Event{Kind: "team_notice", Agent: "Ren", Text: runrecord.TeamComplete})
	if a.work.indicatorTicks != nil {
		t.Fatal("peer left a live indicator")
	}
}
