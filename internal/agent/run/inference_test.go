// Purpose: Verify all main-agent calls use the configured generation parameters.
// Pattern: Runtime behavior tests with captured generation requests.
// Usage: go test ./internal/agent/run -run TestInference.
// Related: internal/agent/run/context.go, internal/agent/inference/settings.go.
package run

import (
	"context"
	"testing"

	"github.com/keonho-kim/meca/internal/agent/inference"
	modelapi "github.com/keonho-kim/meca/internal/agent/model"
	runrecord "github.com/keonho-kim/meca/internal/agent/record"
)

func checkInference(t *testing.T, request modelapi.Request, parameters inference.Parameters) {
	t.Helper()
	if request.Temperature == nil || *request.Temperature != parameters.Temperature || request.MaxOutput != parameters.MaxOutputTokens {
		t.Fatalf("request sampling=%v/%d; want %+v", request.Temperature, request.MaxOutput, parameters)
	}
}

func TestInferenceMainParametersStayStable(t *testing.T) {
	g := &generator{replies: []string{nativeCall("write_file", map[string]any{"path": "a", "content": "new"}), nativeCall("execute_command", map[string]any{"command": "verify"}), "Verified"}}
	r := fixture(g, &executor{}, &journal{})
	settings := inference.Defaults()
	settings.Agent.Temperature = 0
	r.Inference = &settings
	result, err := r.Run(context.Background(), "change and verify", emit)
	if err != nil || result.Status != runrecord.Answered {
		t.Fatalf("%+v %v", result, err)
	}
	for _, request := range g.requests {
		checkInference(t, request, settings.Agent)
	}
	if len(g.requests) < 2 {
		t.Fatal("sampling was not exercised across a tool result")
	}
}

func TestInferenceMainThinkingPolicyUsesConfirmedSupport(t *testing.T) {
	for _, test := range []struct {
		name, policy string
		supported    bool
		wantThinking bool
		wantEffort   string
	}{
		{name: "inherit", policy: "inherit", supported: true, wantThinking: true, wantEffort: "high"},
		{name: "supported off", policy: "off_if_supported", supported: true},
		{name: "unsupported off", policy: "off_if_supported", wantThinking: true, wantEffort: "high"},
	} {
		t.Run(test.name, func(t *testing.T) {
			g := &generator{replies: []string{"done"}}
			r := fixture(g, &executor{}, &journal{})
			settings := inference.Defaults()
			settings.Agent.Thinking = test.policy
			on := true
			r.Inference, r.Thinking, r.ThinkingSupported, r.ReasoningEffort = &settings, &on, test.supported, "high"
			if _, err := r.Run(t.Context(), "answer", emit); err != nil {
				t.Fatal(err)
			}
			request := g.requests[0]
			if request.Thinking == nil || *request.Thinking != test.wantThinking || request.ReasoningEffort != test.wantEffort {
				t.Fatalf("configured policy did not reach generation: thinking=%v effort=%q", request.Thinking, request.ReasoningEffort)
			}
			if !on || r.ReasoningEffort != "high" {
				t.Fatal("request policy mutated the saved model selection")
			}
		})
	}
}

func TestAutomaticBudgetRetriesUnexecutedCallWithMoreRoom(t *testing.T) {
	g := &generator{replies: []string{nativeCall("write_file", map[string]any{"path": "a", "content": "complete"}), "done"}}
	ex := &executor{}
	r := fixture(g, ex, &journal{})
	var sizes []int
	r.Generator = preparingModel{prepare: func(_ context.Context, req modelapi.Request) (modelapi.PreparedGeneration, error) {
		b := modelapi.InputBudget{Window: 128000, InputTokens: 2000, Expandable: true}
		n, err := req.OutputBudget(b.Window, 0, b.InputTokens)
		b.OutputTokens = n
		return modelapi.PreparedGeneration{Budget: b, Send: func(ctx context.Context, send func(modelapi.Event) error) error {
			sizes = append(sizes, n)
			if len(sizes) == 1 {
				return &modelapi.OutputLimitError{TokenLimit: true, PartialTool: true}
			}
			if err := send(modelapi.Event{Usage: &modelapi.TokenUsage{Input: 2000, Output: 125}}); err != nil {
				return err
			}
			return g.Generate(ctx, req, send)
		}}, err
	}}
	result, err := r.Run(t.Context(), "Write a", emit)
	if err != nil || result.Text != "done" || ex.executed != 1 || len(sizes) != 3 || sizes[1] <= sizes[0] || sizes[2] >= sizes[1] {
		t.Fatalf("budgets=%v writes=%d result=%s err=%v", sizes, ex.executed, result.Text, err)
	}
}
