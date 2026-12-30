// Purpose: Verify finalized Responses text reaches the journal once and empty completions recover within a decision.
// Pattern: Wire-to-run and scripted decision regression tests.
// Usage: go test ./internal/agent/run -run 'TestResponsesFinal|TestEmptyCompletion'.
// Related: internal/provider/protocol/responses/complete.go, internal/agent/run/generate.go, internal/agent/run/loop.go.
package run

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"

	modelapi "github.com/keonho-kim/meca/internal/agent/model"
	"github.com/keonho-kim/meca/internal/agent/modeltest"
	record "github.com/keonho-kim/meca/internal/agent/record"
	"github.com/keonho-kim/meca/internal/provider/connection"
	"github.com/keonho-kim/meca/internal/provider/protocol"
)

func TestResponsesFinal(t *testing.T) {
	const delta = `{"type":"response.output_text.delta","sequence_number":1,"output_index":0,"content_index":0,"item_id":"m","delta":"Draft"}`
	const final = `{"type":"response.completed","response":{"status":"completed","output":[{"type":"message","id":"m","content":[{"type":"output_text","text":"Alpha Beta"}]}]}}`
	for _, kind := range []connection.ProviderKind{connection.OpenAI, connection.LMStudio} {
		t.Run(string(kind), func(t *testing.T) {
			j := &journal{}
			r := fixture(&generator{}, &executor{}, j)
			calls := 0
			r.Generator = modeltest.Generator(func(ctx context.Context, _ modelapi.Request, emit func(modelapi.Event) error) error {
				calls++
				wire := "data: " + delta + "\n\ndata: " + final + "\n\n"
				return protocol.ReadResponse(ctx, &http.Response{Header: http.Header{"Content-Type": {"text/event-stream"}}, Body: io.NopCloser(strings.NewReader(wire))}, kind, emit)
			})
			result, err := r.Run(t.Context(), "Answer.", emit)
			if err != nil || calls != 1 || result.Text != "Alpha Beta" || len(j.messages) != 2 || j.messages[1].Content != result.Text || j.messages[1].Incomplete {
				t.Fatalf("calls=%d result=%q err=%v journal=%+v", calls, result.Text, err, j.messages)
			}
		})
	}
}

func TestEmptyCompletionRecovery(t *testing.T) {
	for _, success := range []bool{true, false} {
		j, tools := &journal{}, &executor{}
		r := fixture(&generator{}, tools, j)
		calls := 0
		r.Generator = modeltest.Generator(func(_ context.Context, request modelapi.Request, emit func(modelapi.Event) error) error {
			calls++
			if calls == 1 {
				if err := emit(modelapi.Event{Delta: "earlier draft", Streaming: true}); err != nil {
					return err
				}
				if err := emit(modelapi.Event{Retry: &modelapi.Retry{Attempt: 2, MaxAttempts: 4}}); err != nil {
					return err
				}
			} else if success {
				return emit(modelapi.Event{Delta: "correct answer", Done: true})
			}
			return emit(modelapi.Event{Thinking: "private thought", Done: true, Streaming: true})
		})
		result, err := r.Run(t.Context(), "Answer.", emit)
		if calls != 2 || tools.executed != 0 || (err == nil) != success {
			t.Fatalf("calls=%d result=%s err=%v", calls, result.Status, err)
		}
		var answers []modelapi.Message
		for _, m := range j.messages {
			if m.Role == "assistant" {
				answers = append(answers, m)
			}
		}
		if len(answers) != 1 || answers[0].Incomplete == success {
			t.Fatalf("answers=%+v", answers)
		}
		if success && (result.Status != record.Answered || answers[0].Content != "correct answer") || !success && (result.Status != record.Stopped || answers[0].Content != "earlier draft") {
			t.Fatal(result, answers)
		}
	}
}

func TestFinalizedPartSurvivesMissingTerminal(t *testing.T) {
	j := &journal{}
	r := fixture(&generator{}, &executor{}, j)
	r.Generator = modeltest.Generator(func(ctx context.Context, _ modelapi.Request, emit func(modelapi.Event) error) error {
		const frame = `data: {"type":"response.output_text.done","output_index":0,"content_index":0,"text":"saved draft"}`
		response := &http.Response{Header: http.Header{"Content-Type": {"text/event-stream"}}, Body: io.NopCloser(strings.NewReader(frame + "\n\n"))}
		return protocol.ReadResponse(ctx, response, connection.OpenAI, emit)
	})
	_, err := r.Run(t.Context(), "Answer.", emit)
	if err == nil || len(j.messages) != 2 || !j.messages[1].Incomplete || j.messages[1].Content != "saved draft" {
		t.Fatalf("lost finalized part after disconnection: err=%v messages=%+v", err, j.messages)
	}
}

func TestThinkingOnlyCompletionCanRecoverWithATool(t *testing.T) {
	j, executor := &journal{}, &executor{}
	r := fixture(&generator{}, executor, j)
	decisions := 0
	r.Generator = modeltest.Generator(func(ctx context.Context, request modelapi.Request, emit func(modelapi.Event) error) error {
		decisions++
		switch decisions {
		case 1:
			reply := `{"status":"completed","output":[{"type":"reasoning","summary":[{"type":"summary_text","text":"Checking the file."}]}]}`
			wire := &http.Response{Header: http.Header{"Content-Type": {"application/json"}}, Body: io.NopCloser(strings.NewReader(reply))}
			return protocol.ReadResponse(ctx, wire, connection.OpenAI, emit)
		case 2:
			if len(request.Tools) == 0 {
				t.Fatal("empty-reply correction disabled tools")
			}
			call := `{"status":"completed","output":[{"type":"function_call","id":"fc","call_id":"unique","name":"codemode","arguments":"{\"code\":\"return await tools.app({action:'inspect_fixture',args:{path:'a'}});\"}"}]}`
			wire := &http.Response{Header: http.Header{"Content-Type": {"application/json"}}, Body: io.NopCloser(strings.NewReader(call))}
			return protocol.ReadResponse(ctx, wire, connection.OpenAI, emit)
		default:
			return emit(modelapi.Event{Delta: "File checked.", Done: true})
		}
	})
	result, err := r.Run(t.Context(), "Check a", emit)
	if err != nil || decisions != 3 || executor.executed != 1 || result.Text != "File checked." {
		t.Fatalf("decisions=%d executed=%d reply=%q err=%v", decisions, executor.executed, result.Text, err)
	}
}
