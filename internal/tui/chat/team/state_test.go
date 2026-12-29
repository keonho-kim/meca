// Purpose: Verify independent display streams and complete projection cleanup without a terminal.
// Pattern: Pure feature-state behavior tests.
// Usage: go test ./internal/tui/chat/team.
// Related: internal/tui/chat/team/state.go, internal/tui/chat/team/events.go.
package team

import (
	"strings"
	"testing"

	runrecord "github.com/keonho-kim/meca/internal/agent/record"
	toolapi "github.com/keonho-kim/meca/internal/agent/tool"
	"github.com/keonho-kim/meca/internal/tui/transcript"
	"github.com/keonho-kim/meca/internal/tui/viewport"
)

func formatter() transcript.Formatter {
	return transcript.Formatter{Redact: func(text string) string { return text }}
}

func TestPeerDepartureKeepsOtherMembersActive(t *testing.T) {
	var state State
	state.Begin()
	output := viewport.View{Follow: true}
	f := formatter()
	for _, id := range []string{"Hana", "Ren"} {
		state.Apply(runrecord.Event{Kind: "team_notice", Agent: id, Text: "joined"}, f, &output)
	}
	// Repeated membership notices must not inflate the cached active count.
	state.Apply(runrecord.Event{Kind: "team_notice", Agent: "Hana", Text: "joined"}, f, &output)
	if state.Count() != 2 {
		t.Fatal(state.Count())
	}
	state.Apply(runrecord.Event{Kind: "tool_started", Agent: "Ren", Call: &toolapi.Call{ID: "call", Name: "read_file"}}, f, &output)
	if !state.HasPendingTools() {
		t.Fatal("missing active tool")
	}
	state.Apply(runrecord.Event{Kind: "team_notice", Agent: "Ren", Text: "left"}, f, &output)
	if state.HasPendingTools() || state.Count() != 1 {
		t.Fatal("closed peer retained pending tool arguments")
	}
}

func TestStatePreservesStreamsAndReleasesOwnedReferences(t *testing.T) {
	var state State
	state.Begin()
	output := viewport.View{Follow: true}
	f := formatter()
	for _, event := range []runrecord.Event{
		{Kind: "stream", Agent: "Hana", Text: "first", Thinking: "private"},
		{Kind: "stream", Agent: "Ren", Text: "second"},
		{Kind: "stream", Agent: "Hana", Text: "first completed"},
		{Kind: "team_progress", Agent: "Hana", Text: "first completed"},
	} {
		state.Apply(event, f, &output)
	}
	var text strings.Builder
	for _, block := range output.Blocks {
		text.WriteString(block.Text)
	}
	if strings.Count(text.String(), "first completed") != 1 || strings.Contains(text.String(), "private") {
		t.Fatal(text.String())
	}
	state.Finish(&output)
	if state.peers != nil || state.tools != nil {
		t.Fatal("closed projection retained per-request data")
	}
	for _, block := range output.Blocks {
		if block.Streaming {
			t.Fatal("finished projection retained active stream")
		}
	}
}
