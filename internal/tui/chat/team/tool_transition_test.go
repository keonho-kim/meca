// Purpose: Keep team tool transitions under the same explicit fold preference as single-mode tools.
// Pattern: Deterministic presentation lifecycle regression.
// Usage: go test ./internal/tui/chat/team -run TestToolTransition.
// Related: internal/tui/chat/team/tools.go, internal/tui/transcript/tools.go, internal/tui/viewport/details.go.
package team

import (
	"strings"
	"testing"

	runrecord "github.com/keonho-kim/meca/internal/agent/record"
	toolapi "github.com/keonho-kim/meca/internal/agent/tool"
	"github.com/keonho-kim/meca/internal/tui/viewport"
)

func TestToolTransitionPreservesFoldPreferenceAndBodyIdentity(t *testing.T) {
	var state State
	output := viewport.View{Follow: true, Collapsed: true}
	f := formatter()
	call := &toolapi.Call{ID: "tool", Name: "execute_command", Arguments: []byte(`{"command":"echo start\n` + strings.Repeat(`long command\n`, 30) + `COMMAND_TAIL"}`)}
	event := runrecord.Event{Kind: "tool_started", Agent: "Hana", Call: call}
	state.Apply(event, f, &output)
	body := output.Blocks[1].ID
	if strings.Contains(output.Blocks[1].Text, "COMMAND_TAIL") {
		t.Fatal("team tool start exposed its full command")
	}
	output.ToggleDetails()
	state.RefreshPending(f, &output)
	if !strings.Contains(output.Blocks[1].Text, "COMMAND_TAIL") {
		t.Fatal("explicit expansion lost pending arguments")
	}
	event.Kind, event.Output = "tool_succeeded", []byte(`{"Stdout":"actual output","Status":"exited","ExitCode":0}`)
	state.Apply(event, f, &output)
	if len(output.Blocks) != 2 || output.Blocks[1].ID != body || !strings.Contains(output.Blocks[1].Text, "actual output") {
		t.Fatal("completion replaced its identity, duplicated the card or lost expansion")
	}
	output.ToggleDetails()
	if strings.Contains(output.Blocks[1].Text, "COMMAND_TAIL") || strings.Contains(output.Blocks[1].Text, "actual output") {
		t.Fatal("team completion ignored explicit folding")
	}
}
