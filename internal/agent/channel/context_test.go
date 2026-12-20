// Purpose: Verify public provenance and immutable reference IDs round-trip independently of the room runtime.
// Pattern: Pure message-format contract tests.
// Usage: go test ./internal/agent/channel.
// Related: internal/agent/channel/context.go, internal/storage/sqlite/team_payloads.go.
package channel

import (
	"strings"
	"testing"

	modelapi "github.com/keonho-kim/meca/internal/agent/model"
)

func TestContextBytesIncludesFrozenAttribution(t *testing.T) {
	prefix := strings.Repeat("frozen contract ", 2000)
	m := Message{From: "Hana", Text: "observed", Prefix: &prefix}
	if m.ContextBytes() < len(m.Context().Content) {
		t.Fatal("frozen attribution escaped the page and cache admission budgets")
	}
}

func TestPublicContextIdentityAndProvenance(t *testing.T) {
	for _, from := range []string{"user", "Hana"} {
		const text = "Keep the current interface."
		message := Message{Sequence: 17, From: from, Text: text}.Context()
		sequence, ok := Sequence(message)
		if !ok || sequence != 17 || message.Source == nil || message.Source.Author != from || IsPeer(message) != (from != "user") {
			t.Fatalf("identity changed: %+v", message)
		}
		if from == "user" && (message.Role != "user" || message.Content != text) {
			t.Fatal("user instruction changed")
		}
		if from != "user" && (!strings.Contains(message.Content, from) || !strings.HasSuffix(message.Content, text)) {
			t.Fatal("peer provenance missing")
		}
	}
	for _, id := range []string{"message_17", "peer:Hana/0", "room:user/-1", "peer:Hana/not-a-number"} {
		if _, ok := Sequence(modelapi.Message{ID: id}); ok {
			t.Fatalf("invalid context identity accepted: %s", id)
		}
	}
}
