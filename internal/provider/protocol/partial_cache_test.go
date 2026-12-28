// Purpose: Check replay and request fidelity for oversized native histories.
// Pattern: Differential protocol and resource regression tests.
// Usage: go test ./internal/provider/protocol.
// Related: internal/provider/protocol/encoded_history.go, internal/provider/protocol/source_history.go.
package protocol

import (
	"encoding/json"
	"io"
	"reflect"
	"strings"
	"testing"

	modelapi "github.com/keonho-kim/meca/internal/agent/model"
	toolapi "github.com/keonho-kim/meca/internal/agent/tool"
	"github.com/keonho-kim/meca/internal/provider/connection"
)

func TestOversizedNativeHistoryPreservesWireAndReplay(t *testing.T) {
	for _, kind := range []connection.ProviderKind{connection.OpenRouter, connection.VLLM, connection.SGLang, connection.LiteLLM, connection.LMStudio, connection.Ollama} {
		t.Run(string(kind), func(t *testing.T) {
			e := NewEncoder(128 * 1024)
			defer e.Clear()
			source := []modelapi.Message{{Role: "system", Content: strings.Repeat("instructions ", 6000)}, {Role: "assistant", Calls: []toolapi.Call{{ID: "a", Name: "write_file", Arguments: []byte(`{"path":"a","content":"` + strings.Repeat("x", 256*1024) + `"}`)}}}, {Role: "tool", ToolCallID: "a", ToolName: "write_file", Content: `{"changed":true}`}}
			request := modelapi.Request{ModelID: "model", MaxOutput: 32}

			var first Body
			for step := range 3 {
				if step == 2 {
					source[1].Calls[0].Arguments[9] = 'b'
				}
				plain, err := Messages(t.Context(), kind, source)
				if err != nil {
					t.Fatal(err)
				}
				_, want, err := Encode(kind, "https://model", nil, request, plain, Controls{})
				if err != nil {
					t.Fatal(err)
				}
				prepared, err := e.Messages(t.Context(), kind, "model", source)
				if err != nil {
					t.Fatal(err)
				}
				_, body, err := e.Encode(kind, "https://model", nil, request, prepared, Controls{})
				if err != nil {
					t.Fatal(err)
				}
				got, err := io.ReadAll(body.Reader())
				var a, b any
				if err != nil || json.Unmarshal(want, &a) != nil || json.Unmarshal(got, &b) != nil || !reflect.DeepEqual(a, b) {
					t.Fatal("overflow request changed", err)
				}
				if e.retained+e.tools.bytes > e.limit() {
					t.Fatal("overflow exceeded its budget")
				}

				if step == 0 {
					first = body
				}
			}
			e.Clear()
			if got, err := io.ReadAll(first.Reader()); err != nil || len(got) != first.Len() {
				t.Fatal("old overflow body lost replay ownership", err)
			}
		})
	}
}
