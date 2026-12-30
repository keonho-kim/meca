// Purpose: Verify serving API effort encoding, OFF omission and rejection before transport.
// Pattern: HTTP contract tests.
// Usage: go test ./internal/provider/httpclient -run TestEffort.
// Related: internal/provider/protocol/controls.go, internal/provider/connection/reasoning_options.go.
package httpclient

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"testing"

	modelapi "github.com/keonho-kim/meca/internal/agent/model"
	modelconn "github.com/keonho-kim/meca/internal/provider/connection"
)

func TestEffortWireAndThinkingOff(t *testing.T) {
	for _, test := range []struct {
		model, effort string
		provider      modelconn.ProviderKind
	}{
		{"Qwen/Qwen3.8-27B", "medium", modelconn.VLLM},
		{"Qwen/Qwen3.8-27B", "low", modelconn.SGLang},
		{"nvidia/NVIDIA-Nemotron-3-Super-120B-A12B-BF16", "low", modelconn.VLLM},
		{"nvidia/NVIDIA-Nemotron-3-Super-120B-A12B-BF16", "high", modelconn.VLLM},
		{"deepseek-ai/DeepSeek-V4-Flash", "max", modelconn.VLLM},
	} {
		t.Run(fmt.Sprintf("%s/%s", test.model, test.effort), func(t *testing.T) {
			var on bool
			client := bufferedClient(t, test.provider, func(w http.ResponseWriter, r *http.Request) {
				var body map[string]any
				if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
					t.Error(err)
					return
				}
				template, _ := body["chat_template_kwargs"].(map[string]any)
				actual, present := body["reasoning_effort"]
				if test.provider == modelconn.SGLang {
					actual, present = template["reasoning_effort"]
				}
				if on && (!present || actual != test.effort) {
					t.Errorf("effort missing/wrong: %+v", body)
				}
				if !on {
					if _, present := body["reasoning_effort"]; present {
						t.Error("OFF sent reasoning_effort")
					}
					if _, present := template["reasoning_effort"]; present {
						t.Error("OFF sent template effort")
					}
				}
				w.Header().Set("Content-Type", "application/json")
				fmt.Fprint(w, `{"choices":[{"message":{"content":"answer"},"finish_reason":"stop"}]}`)
			})
			for _, on = range []bool{true, false} {
				err := client.Generate(t.Context(), modelapi.Request{ModelID: test.model, Thinking: &on, ReasoningEffort: test.effort, MaxOutput: 128, Messages: []modelapi.Message{{Role: "user", Content: "hello"}}}, func(modelapi.Event) error { return nil })
				if err != nil {
					t.Fatal(err)
				}
			}
		})
	}
}

func TestEffortInvalidValuesNeverReachServer(t *testing.T) {
	for _, value := range []string{"invented", "full", "none"} {
		client := bufferedClient(t, modelconn.VLLM, func(w http.ResponseWriter, r *http.Request) { t.Error("invalid effort reached server") })
		on := true
		err := client.Generate(context.Background(), modelapi.Request{ModelID: "models/bin/model114", Thinking: &on, ReasoningEffort: value, MaxOutput: 128, Messages: []modelapi.Message{{Role: "user", Content: "hello"}}}, func(modelapi.Event) error { return nil })
		if err == nil {
			t.Fatalf("accepted effort %q", value)
		}
	}
}
