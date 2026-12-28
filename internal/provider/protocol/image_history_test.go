// Purpose: Verify native multimodal message groups across request changes.
// Pattern: Differential protocol and bounded-resource tests.
// Usage: go test ./internal/provider/protocol.
// Related: internal/provider/protocol/source_history.go, internal/provider/protocol/images.go.
package protocol

import (
	"slices"
	"strings"
	"testing"

	"github.com/keonho-kim/meca/internal/agent/media"
	modelapi "github.com/keonho-kim/meca/internal/agent/model"
	toolapi "github.com/keonho-kim/meca/internal/agent/tool"
	"github.com/keonho-kim/meca/internal/provider/connection"
)

func TestImageHistoryPreservesNativeGroups(t *testing.T) {
	picture, err := media.New("image.png", "image/png", "png", 1, 1, []byte(strings.Repeat("x", 128*1024)))
	if err != nil {
		t.Fatal(err)
	}
	for _, kind := range []connection.ProviderKind{connection.OpenRouter, connection.VLLM, connection.SGLang, connection.LiteLLM, connection.LMStudio, connection.Ollama} {
		t.Run(string(kind), func(t *testing.T) {
			var encoder Encoder
			t.Cleanup(encoder.Clear)
			source := []modelapi.Message{{Role: "assistant", Calls: []toolapi.Call{{ID: "a", Name: "view_image", Arguments: []byte(`{"path":"image.png"}`)}}}, {Role: "tool", ToolCallID: "a", ToolName: "view_image", Content: "image", Images: []media.Image{picture}}, {Role: "assistant", Content: "observed"}}
			request := modelapi.Request{ModelID: "model", MaxOutput: 32}

			for step := range 5 {
				if step == 2 {
					source[1].Images[0].Path = "renamed.png"
				}
				if step == 3 {
					source[1].Images = nil
				}
				plain, err := Messages(t.Context(), kind, source)
				if err != nil {
					t.Fatal(err)
				}
				cached, err := encoder.Messages(t.Context(), kind, "model", source)
				if err != nil {
					t.Fatal(err)
				}
				if len(cached) != len(plain) {
					t.Fatal("image group changed message count")
				}
				for i := range cached {
					if cached[i].HasImages() != plain[i].HasImages() {
						t.Fatal("cached images would enter text tokenization")
					}
				}
				assertWireRequest(t, &encoder, kind, request, plain, cached, Controls{})
				request.Messages = source
				prepared, err := encoder.RequestMessages(t.Context(), kind, request, Controls{})
				if err != nil {
					t.Fatal(err)
				}
				if slices.ContainsFunc(prepared, Message.HasImages) != slices.ContainsFunc(plain, Message.HasImages) {
					t.Fatal("request preparation changed text-only tokenizer eligibility")
				}
				assertWireRequest(t, &encoder, kind, request, plain, prepared, Controls{})
				if step == 4 {
					encoder.Clear()
					if encoder.groups != nil || encoder.history != nil {
						t.Fatal("image cache survived clear")
					}
				}
			}
		})
	}
}
