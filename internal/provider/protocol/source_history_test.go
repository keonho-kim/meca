// Purpose: Verify native source caching preserves provider bytes and detects mutable call changes.
// Pattern: Differential request and resource regression tests.
// Usage: go test ./internal/provider/protocol -run TestSourceHistory.
// Related: internal/provider/protocol/source_history.go, internal/provider/protocol/encoder_test.go.
package protocol

import (
	"encoding/json"
	"strings"
	"testing"

	modelapi "github.com/keonho-kim/meca/internal/agent/model"
	toolapi "github.com/keonho-kim/meca/internal/agent/tool"
	"github.com/keonho-kim/meca/internal/provider/connection"
)

func TestSourceHistoryPreservesNativeRequests(t *testing.T) {
	for _, kind := range []connection.ProviderKind{connection.OpenRouter, connection.VLLM, connection.LMStudio, connection.OpenAI, connection.Ollama, connection.SGLang, connection.LiteLLM} {
		t.Run(string(kind), func(t *testing.T) {
			var encoder Encoder
			defer encoder.Clear()
			source := []modelapi.Message{{Role: "assistant", Content: "Writing", Calls: []toolapi.Call{{ID: "one", Name: "write_file", Arguments: json.RawMessage(`{"path":"a","content":"` + strings.Repeat("x", cacheThreshold) + `"}`)}}}, {Role: "tool", ToolCallID: "one", ToolName: "write_file", Content: `{"ok":true}`}}
			request := modelapi.Request{ModelID: "model", MaxOutput: 123}
			for step := range 3 {
				if step == 2 {
					source[0].Calls[0].Arguments[9] = 'b'
				}
				plain, err := Messages(t.Context(), kind, source)
				if err != nil {
					t.Fatal(err)
				}
				prepared, err := encoder.Messages(t.Context(), kind, request.ModelID, source)
				if err != nil {
					t.Fatal(err)
				}
				assertWireRequest(t, &encoder, kind, request, plain, prepared, Controls{})
			}
			source[0].Calls[0].Arguments[0] = '!'
			if _, err := encoder.Messages(t.Context(), kind, request.ModelID, source); err == nil || encoder.history != nil {
				t.Fatal("invalid mutated arguments were trusted")
			}
		})
	}
}

func TestRequestPrefixAcrossRevisions(t *testing.T) {
	for _, kind := range []connection.ProviderKind{connection.OpenAI, connection.OpenRouter, connection.VLLM} {
		var enc Encoder
		r := modelapi.Request{ModelID: "model", MaxOutput: 128, Messages: []modelapi.Message{{Role: "user", Content: strings.Repeat("source", cacheThreshold)}}}
		for i := range 7 {
			switch i {
			case 3:
				r.Messages[1].Content = "changed"
			case 4:
				r.Messages[1].TransientObservation = true
			case 5:
				r.Messages = r.Messages[:1]
			default:
				r.Messages = append(r.Messages, modelapi.Message{Role: "assistant", Content: "ok"})
			}
			plain, err := Messages(t.Context(), kind, r.Messages)
			if err != nil {
				t.Fatal(err)
			}
			prepared, err := enc.RequestMessages(t.Context(), kind, r, Controls{})
			if err != nil {
				t.Fatal(err)
			}
			assertWireRequest(t, &enc, kind, r, plain, prepared, Controls{})
		}
	}
}

func TestRevisedMessageBetweenUnchangedNativeGroups(t *testing.T) {
	for _, kind := range []connection.ProviderKind{connection.OpenAI, connection.OpenRouter} {
		var enc Encoder
		r := modelapi.Request{ModelID: "model", MaxOutput: 128, Messages: []modelapi.Message{
			{Role: "user", Content: strings.Repeat("evidence", cacheThreshold)},
			{Role: "assistant", Content: "first"},
			{Role: "assistant", Calls: []toolapi.Call{{ID: "id", Name: "inspect", Arguments: json.RawMessage(`{"path":"source"}`)}}},
			{Role: "tool", ToolName: "inspect", ToolCallID: "id", Content: strings.Repeat("payload", 1024)},
		}}
		for _, text := range []string{"initial", "changed", "shorter"} {
			r.Messages[1].Content = text
			if text == "shorter" {
				r.Messages[3].Content = "new observation"
			}
			plain, err := Messages(t.Context(), kind, r.Messages)
			if err != nil {
				t.Fatal(err)
			}
			prepared, err := enc.RequestMessages(t.Context(), kind, r, Controls{})
			if err != nil {
				t.Fatal(err)
			}
			assertWireRequest(t, &enc, kind, r, plain, prepared, Controls{})
		}
	}
}
