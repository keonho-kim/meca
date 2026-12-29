// Purpose: Verify model reasoning controls from discovery through generation.
// Pattern: Feature-level behavior tests.
// Usage: go test ./internal/provider/httpclient.
// Related: internal/provider/connection/reasoning_options.go, internal/provider/protocol/native/frame.go, internal/provider/discovery/ollama.go.
package httpclient

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"

	modelapi "github.com/keonho-kim/meca/internal/agent/model"
	modelconn "github.com/keonho-kim/meca/internal/provider/connection"
)

func TestThinking(t *testing.T) {
	client := mockClient(t, modelconn.Ollama, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/ps" {
			fmt.Fprint(w, `{"models":[]}`)
			return
		}
		if r.URL.Path == "/api/show" {
			fmt.Fprint(w, `{"thinking":{"values":[true,false]}}`)
			return
		}
		var payload map[string]json.RawMessage
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Error(err)
		}
		if string(payload["think"]) != "false" {
			t.Errorf("think = %s", payload["think"])
		}
		w.Header().Set("Content-Type", "application/x-ndjson")
		fmt.Fprintln(w, `{"message":{"thinking":"inspect","content":"answer"},"done":true}`)
	})
	supported, err := thinkingControl(client, context.Background(), "model")
	if err != nil || !supported {
		t.Fatalf("discovery: %v %v", supported, err)
	}
	off := false
	reason := ""
	err = client.Generate(context.Background(), modelapi.Request{ModelID: "model", MaxOutput: 128, Thinking: &off, Messages: []modelapi.Message{{Role: "user", Content: "hello"}}}, func(e modelapi.Event) error { reason += e.Thinking; return nil })
	if err != nil || reason != "inspect" {
		t.Fatalf("thinking: %q %v", reason, err)
	}
}

func TestAdvertisedThinkingDefault(t *testing.T) {
	for _, test := range []struct {
		kind modelconn.ProviderKind
		body string
	}{
		{modelconn.Ollama, `{"thinking":{"values":[true,false],"default":false}}`},
		{modelconn.LMStudio, `{"models":[{"type":"llm","key":"m","capabilities":{"reasoning":{"allowed_options":["off","low","high"],"default":"off"}}}]}`},
		{modelconn.OpenRouter, `{"data":[{"id":"m","reasoning":{"default_enabled":false}}]}`},
	} {
		t.Run(string(test.kind), func(t *testing.T) {
			c := mockClient(t, test.kind, func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/api/ps" {
					fmt.Fprint(w, `{"models":[]}`)
					return
				}
				fmt.Fprint(w, test.body)
			})
			info, err := prepareModel(c, context.Background(), "m")
			if err != nil || info.Reasoning == nil || info.Reasoning.DefaultOn == nil || *info.Reasoning.DefaultOn {
				t.Fatalf("metadata=%+v err=%v", info, err)
			}
		})
	}
}

func TestReasoningToggleChecksOff(t *testing.T) {
	c := mockClient(t, modelconn.Ollama, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/show" {
			fmt.Fprint(w, `{"thinking":{"values":[false,true]}}`)
			return
		}
		if r.URL.Path == "/api/ps" {
			fmt.Fprint(w, `{"models":[]}`)
			return
		}
		var body struct{ Messages []struct{ Content string } }
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Error(err)
			return
		}
		answer, reason := "Hello!", ""
		if strings.Contains(body.Messages[len(body.Messages)-1].Content, "17 times 23") {
			answer, reason = "391", "always thinking"
		}
		if err := json.NewEncoder(w).Encode(map[string]any{"message": map[string]string{"content": answer, "thinking": reason}, "done": true}); err != nil {
			t.Error(err)
		}
	})
	_, err := diagnose(c, context.Background(), "alias")
	if err == nil || !strings.Contains(err.Error(), "OFF") {
		t.Fatalf("ignored OFF was accepted: %v", err)
	}
}
