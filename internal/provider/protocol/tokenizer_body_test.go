// Purpose: Verify segmented tokenization preserves exact messages, lengths and replay cursors.
// Pattern: Differential wire-format tests.
// Usage: go test ./internal/provider/protocol -run TestTokenizerBody.
// Related: internal/provider/protocol/tokenizer_body.go, internal/provider/protocol/source_history.go.
package protocol

import (
	"bytes"
	"encoding/json"
	"io"
	"strings"
	"testing"

	modelapi "github.com/keonho-kim/meca/internal/agent/model"
	toolapi "github.com/keonho-kim/meca/internal/agent/tool"
	"github.com/keonho-kim/meca/internal/provider/connection"
)

func TestTokenizerBodyPreservesCachedAndChangedNativeHistory(t *testing.T) {
	var encoder Encoder
	defer encoder.Clear()
	source := []modelapi.Message{{Role: "assistant", Calls: []toolapi.Call{{ID: "one", Name: "write_file", Arguments: json.RawMessage(`{"path":"x","content":"` + strings.Repeat("x", 1<<20) + `"}`)}}}}
	header := struct {
		Model string `json:"model"`
	}{"model"}
	for step := range 5 {
		switch step {
		case 2:
			source = append(source, modelapi.Message{Role: "tool", ToolCallID: "one", ToolName: "write_file", Content: "observed result"})
		case 3:
			source[1].Content = "replacement result"
			source[1].TransientObservation = true
		case 4:
			source = source[:1]
		}
		plain, err := Messages(t.Context(), connection.VLLM, source)
		if err != nil {
			t.Fatal(err)
		}
		want, err := wireJSON.Marshal(struct {
			Model    string    `json:"model"`
			Messages []Message `json:"messages"`
		}{header.Model, plain})
		if err != nil {
			t.Fatal(err)
		}
		request := modelapi.Request{ModelID: header.Model, MaxOutput: 12, Messages: source}
		messages, err := encoder.RequestMessages(t.Context(), connection.VLLM, request, Controls{})
		if err != nil {
			t.Fatal(err)
		}
		body, err := TokenizerBody(messages, header)
		if err != nil {
			t.Fatal(err)
		}
		first, err := io.ReadAll(body.Reader())
		if err != nil || len(first) != body.Len() {
			t.Fatal("invalid tokenizer body length", err)
		}
		if !bytes.Equal(want, first) {
			t.Fatal("tokenizer request changed")
		}
		_, generated, err := encoder.Encode(connection.VLLM, "https://model.test", nil, request, messages, Controls{})
		if err != nil {
			t.Fatal(err)
		}
		var tokenized, generation struct{ Messages json.RawMessage }
		if err := json.Unmarshal(first, &tokenized); err != nil {
			t.Fatal(err)
		}
		if err := json.NewDecoder(generated.Reader()).Decode(&generation); err != nil || !bytes.Equal(generation.Messages, tokenized.Messages) {
			t.Fatal("generation and tokenizer disagree", err)
		}
		reader := body.Reader().(*bodyReader)
		if _, err = reader.Read(make([]byte, 17)); err != nil {
			t.Fatal(err)
		}
		again, err := io.ReadAll(reader.Replay())
		if err != nil || !bytes.Equal(first, again) {
			t.Fatal("tokenizer retry reused a consumed cursor", err)
		}
	}
}
