// Purpose: Verify direction changes join the real history after completed tool outcomes.
// Pattern: Deterministic input-queue regression tests.
// Usage: go test ./internal/agent/run -run TestSteering.
// Related: internal/agent/run/steering.go, internal/agent/run/run.go.
package run

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/keonho-kim/meca/internal/agent/model"
	"github.com/keonho-kim/meca/internal/agent/modeltest"
	runrecord "github.com/keonho-kim/meca/internal/agent/record"
	toolapi "github.com/keonho-kim/meca/internal/agent/tool"
)

func TestSteeringAfterToolOutcomeAndBeforeFinal(t *testing.T) {
	g := &generator{replies: []string{nativeCall("write_file", map[string]any{"path": "a", "content": "one"}), "Updated approach", "Finished"}}
	j := &journal{}
	tools := &executor{}
	r := fixture(g, tools, j)
	delivered := false
	r.PollSteering = func() []string {
		if tools.executed == 1 && !delivered {
			delivered = true
			return []string{"Also include the endpoint"}
		}
		return nil
	}
	var published string
	result, err := r.Run(context.Background(), "Implement a", func(e runrecord.Event) error {
		if e.Kind == "user_message" {
			published = e.Presentation
		}
		return nil
	})
	if err != nil || result.Status != runrecord.Answered {
		t.Fatalf("%+v %v", result, err)
	}
	if !delivered || len(g.requests) != 2 {
		t.Fatalf("requests=%d delivered=%v", len(g.requests), delivered)
	}
	var user, tool int
	for i, m := range j.messages {
		if m.Role == "tool" {
			tool = i
		}
		if m.Content == "Also include the endpoint" {
			user = i
		}
	}
	if published == "" || published != j.messages[user].Presentation {
		t.Fatal("steer lost its stored display identity")
	}
	if user <= tool {
		t.Fatal("steering preceded the completed tool result")
	}
}

func TestSteeringArrivingDuringAnswerContinuesWithoutRegeneration(t *testing.T) {
	g := &generator{replies: []string{"First answer", "Updated answer"}}
	j := &journal{}
	r := fixture(g, &executor{}, j)
	delivered := false
	r.PollSteering = func() []string {
		if len(g.requests) == 1 && !delivered {
			delivered = true
			return []string{"Use the new requirement"}
		}
		return nil
	}
	result, err := r.Run(context.Background(), "Original requirement", emit)
	if err != nil || result.Text != "Updated answer" || len(g.requests) != 2 {
		t.Fatalf("%+v %v", result, err)
	}
	if j.messages[1].Content != "First answer" || j.messages[2].Content != "Use the new requirement" {
		t.Fatalf("history reordered: %+v", j.messages)
	}
}

func TestSteerKeepsCommittedEffectsAndDiscardsUnfinishedCalls(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	g := &generator{replies: []string{nativeCall("write_file", map[string]any{"path": "a", "content": "one"})}}
	j, tools := &journal{}, &executor{}
	r := fixture(g, tools, j)
	ready := make(chan struct{}, 1)
	r.SteeringReady = ready
	var pending []string
	r.PollSteering = func() []string {
		values := pending
		pending = nil
		return values
	}
	var calls int
	r.Generator = modeltest.Generator(func(ctx context.Context, req model.Request, send func(model.Event) error) error {
		calls++
		switch calls {
		case 1:
			return g.Generate(ctx, req, send)
		case 2:
			if err := send(model.Event{Delta: "Wrote file", Streaming: true, ToolBytes: 7, Usage: &model.TokenUsage{Input: 14, Output: 3}}); err != nil {
				return err
			}
			<-ctx.Done()
			// A late completion from the discarded stream cannot admit an effect.
			return send(model.Event{Calls: []toolapi.Call{batchCall("late", "write_file", map[string]any{"path": "b", "content": "two"})}, Done: true})
		}
		paired := false
		for i, m := range req.Messages {
			if m.Role == "tool" && i > 0 {
				before := req.Messages[i-1]
				paired = len(before.Calls) == 1 && before.Calls[0].ID == m.ToolCallID
			}
		}
		m := req.Messages
		if !paired || len(m) < 3 || !strings.Contains(m[len(m)-3].Content, "Wrote file") || m[len(m)-2].Content != "Leave b alone" || m[len(m)-1].Content != "Explain a" {
			t.Error("completed tool pair, draft or ordered instructions missing")
		}
		return send(model.Event{Delta: "Explanation", Done: true})
	})
	result, err := r.Run(ctx, "Write a", func(e runrecord.Event) error {
		if e.Kind == "stream" && e.Text == "Wrote file" {
			pending = []string{"Leave b alone", "Explain a"}
			ready <- struct{}{}
		}
		return nil
	})
	charges := 0
	for _, event := range j.events {
		if event.Kind == "usage" && event.Usage.Output == 3 {
			charges++
		}
	}
	if err != nil || result.Text != "Explanation" || result.HadToolFailure || calls != 3 || tools.executed != 1 || charges != 1 {
		t.Fatalf("result=%+v err=%v calls=%d effects=%d charges=%d", result, err, calls, tools.executed, charges)
	}
}
