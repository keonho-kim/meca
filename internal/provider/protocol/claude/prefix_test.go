// Purpose: Normalize adjacent roles while preserving signed text-block and role boundaries.
// Pattern: Conversation fingerprint contract tests.
// Usage: go test ./internal/provider/protocol/claude -run TestPrefix.
// Related: internal/provider/protocol/claude/prefix.go, internal/provider/protocol/claude_request.go.
package claude

import (
	"bytes"
	"encoding/json"
	"testing"
)

func TestPrefixReplaysCanonicalSignedBlocks(t *testing.T) {
	prefix := NewPrefix("rules", nil)
	if err := prefix.Append("user", []Block{{Type: "text", Text: "한글 <a>&\n"}}); err != nil {
		t.Fatal(err)
	}
	var thinking Block
	if err := json.Unmarshal([]byte(`{"type":"thinking","signature":"opaque","extra":9007199254740993}`), &thinking); err != nil {
		t.Fatal(err)
	}
	for _, block := range []Block{thinking, {Type: "tool_use", ID: "one", Name: "inspect", Input: json.RawMessage(`{ "path":"a<b" }`)}} {
		got, err := prefix.AppendBlock("assistant", block)
		want, marshalErr := json.Marshal(block)
		if err != nil || marshalErr != nil || !bytes.Equal(got, want) {
			t.Fatal("wire block differs from signed JSON", err, marshalErr)
		}
	}
	// Persisted continuations use the original v1 prefix even after an upgrade.
	if prefix.Value() != "b86661000065dc61ecf95c4cd68dcbaefb20f6674a43c1205dd9fb219a9e1f28" {
		t.Fatal("changed the persisted Claude prefix")
	}
}

func TestPrefixMatchesWireGroupingAndKeepsBlockBoundaries(t *testing.T) {
	left := NewPrefix("rules", nil)
	right := NewPrefix("rules", []byte("null"))
	for _, text := range []string{"one", "two"} {
		if err := left.Append("user", []Block{{Type: "text", Text: text}}); err != nil {
			t.Fatal(err)
		}
	}
	if err := right.Append("user", []Block{{Type: "text", Text: "one"}, {Type: "text", Text: "two"}}); err != nil {
		t.Fatal(err)
	}
	if left.Value() != right.Value() {
		t.Fatal("identical wire grouping had different prefixes")
	}
	coalesced := NewPrefix("rules", nil)
	if err := coalesced.Append("user", []Block{{Type: "text", Text: "onetwo"}}); err != nil {
		t.Fatal(err)
	}
	if coalesced.Value() == left.Value() {
		t.Fatal("text block boundaries were discarded")
	}
	other := NewPrefix("rules", nil)
	if err := other.Append("assistant", []Block{{Type: "text", Text: "one"}, {Type: "text", Text: "two"}}); err != nil {
		t.Fatal(err)
	}
	if other.Value() == left.Value() {
		t.Fatal("role boundaries were discarded")
	}
}
