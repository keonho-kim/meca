// Purpose: Verify image payload dialects and preserve native multi-tool result ordering.
// Pattern: Provider request contract tests.
// Usage: go test ./internal/provider/protocol -run TestImage.
// Related: internal/provider/protocol/input.go, internal/provider/protocol/images.go.
package protocol

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/png"
	"strings"
	"testing"

	"github.com/keonho-kim/meca/internal/agent/media"
	modelapi "github.com/keonho-kim/meca/internal/agent/model"
	toolapi "github.com/keonho-kim/meca/internal/agent/tool"
	"github.com/keonho-kim/meca/internal/provider/connection"
	"github.com/keonho-kim/meca/internal/provider/protocol/native"
)

func TestImageRequestDialectsAndNativeOrdering(t *testing.T) {
	picture, err := media.New("shot.png", "image/png", "png", 16, 16, []byte("immutable-image-bytes"))
	if err != nil {
		t.Fatal(err)
	}
	calls := []toolapi.Call{{ID: "image-call", Name: "view_image", Arguments: json.RawMessage(`{"path":"shot.png"}`)}, {ID: "other-call", Name: "execute_command", Arguments: json.RawMessage(`{"command":"pwd"}`)}}
	source := []modelapi.Message{{Role: "assistant", Calls: calls}, {Role: "tool", ToolName: "view_image", ToolCallID: "image-call", Content: "dimensions", Images: []media.Image{picture}}, {Role: "tool", ToolName: "execute_command", ToolCallID: "other-call", Content: "/project"}, {Role: "assistant", Content: "Seen"}}
	for _, kind := range []connection.ProviderKind{connection.VLLM, connection.SGLang, connection.LiteLLM, connection.OpenRouter, connection.Ollama, connection.LMStudio} {
		t.Run(string(kind), func(t *testing.T) {
			messages, err := Messages(t.Context(), kind, source)
			if err != nil || len(messages) != 5 || messages[1].Role != "tool" || messages[2].Role != "tool" || messages[3].Role != "user" {
				t.Fatalf("ordering: %+v %v", messages, err)
			}
			_, body, err := Encode(kind, "http://model", nil, modelapi.Request{ModelID: "m", MaxOutput: 32}, messages, Controls{})
			if err != nil {
				t.Fatal(err)
			}
			var payload map[string]json.RawMessage
			if err := json.Unmarshal(body, &payload); err != nil {
				t.Fatal(err)
			}
			encoded := base64.StdEncoding.EncodeToString(picture.Data)
			if !strings.Contains(string(body), encoded) || !strings.Contains(string(body), "Tool image") {
				t.Fatal("image bytes missing")
			}
			switch kind {
			case connection.Ollama:
				if len(messages[3].Images) != 1 || strings.Contains(string(body), "data:image/") {
					t.Fatal("Ollama needs bare base64 images")
				}
			case connection.LMStudio:
				if !strings.Contains(string(body), `"type":"input_image"`) || !strings.Contains(string(body), `"type":"function_call_output"`) {
					t.Fatal("Responses image or tool result missing")
				}
			default:
				if !strings.Contains(string(body), `"type":"image_url"`) {
					t.Fatal("chat image part missing")
				}
			}
		})
	}
}

func TestUserAttachmentUsesModelPixelsWithoutChangingHistory(t *testing.T) {
	var b bytes.Buffer
	// A thin panorama exercises the long edge without a large test file.
	if err := png.Encode(&b, image.NewRGBA(image.Rect(0, 0, 8192, 64))); err != nil {
		t.Fatal(err)
	}
	src, err := media.New("map.png", "image/png", "png", 8192, 64, b.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	original := bytes.Clone(src.Data)
	request := modelapi.Request{ModelID: "model", MaxOutput: 32, Messages: []modelapi.Message{{Role: "user", Content: "Inspect", Images: []media.Image{src}}}}
	for _, kind := range []connection.ProviderKind{connection.OpenAI, connection.Claude, connection.Gemini, connection.OpenRouter, connection.Ollama, connection.LMStudio} {
		t.Run(string(kind), func(t *testing.T) {
			var enc Encoder
			defer enc.Clear()
			prepared, err := enc.RequestMessages(t.Context(), kind, request, Controls{})
			if err != nil || len(prepared) != 1 || !prepared[0].HasImages() {
				t.Fatalf("attachment missing: %v", err)
			}
			_, body, err := Encode(kind, "https://model.test", nil, request, prepared, Controls{})
			if err != nil {
				t.Fatal(err)
			}
			if bytes.Contains(body, []byte("tools.io")) || bytes.Contains(body, []byte(src.Digest)) || !bytes.Contains(body, []byte("map.png")) {
				t.Fatal("user image misattributed or internal identity exposed")
			}
			var payload string
			if kind == connection.Ollama {
				payload = prepared[0].Images[0]
			} else {
				parts := prepared[0].Content.([]native.ContentPart)
				_, payload, _ = native.DataImage(parts[len(parts)-1].ImageURL.URL)
			}
			if payload == "" || !bytes.Contains(body, []byte(payload)) {
				t.Fatal("model image absent from the encoded request")
			}
			raw, err := base64.StdEncoding.DecodeString(payload)
			if err != nil {
				t.Fatal(err)
			}
			config, err := png.DecodeConfig(bytes.NewReader(raw))
			if err != nil || config.Width != 4096 || config.Height != 32 {
				t.Fatal(config, err)
			}
			saved := request.Messages[0].Images[0]
			if saved.Digest != src.Digest || saved.Width != 8192 || !bytes.Equal(saved.Data, original) {
				t.Fatal("history changed")
			}
		})
	}
}
