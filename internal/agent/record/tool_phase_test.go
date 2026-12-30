// Purpose: Distinguish a returned command observation from its still-running process.
// Pattern: Pure execution-fact regression.
// Usage: go test ./internal/agent/record -run TestToolPhase.
// Related: internal/agent/record/tool_phase.go, internal/serverapi/projection.go.
package record

import (
	"github.com/keonho-kim/meca/internal/agent/tool"
	"testing"
)

func TestToolPhase(t *testing.T) {
	for _, state := range []string{"waiting", "running", "finalizing"} {
		event := Event{Kind: "tool_succeeded", Call: &tool.Call{Name: "execute_command"}, Operation: &tool.Operation{Process: &tool.ProcessOutcome{Status: state}}}
		if event.ToolPhase() != ToolRunning || !ToolReturned(event.Kind) || event.DisplayEffect().Kind != "processStarted" {
			t.Fatal(state, event.ToolPhase())
		}
	}
	if (Event{Kind: "tool_failed"}).ToolPhase() != ToolFailed {
		t.Fatal("failed call was not terminal")
	}
	if (Event{Kind: "tool_succeeded"}).ToolPhase() != ToolSucceeded {
		t.Fatal("ordinary success was not terminal")
	}

	for _, tc := range []struct {
		status string
		phase  ToolPhase
	}{
		{"tool_succeeded", ToolSucceeded}, {"tool_failed", ToolFailed}, {"", ToolUnknown},
	} {
		event := Event{Kind: "command_finished", Call: &tool.Call{Name: "execute_command"}, Operation: &tool.Operation{Status: tc.status, Process: &tool.ProcessOutcome{Status: "exited", ExitCode: 7}}}
		effect := event.DisplayEffect()
		if tc.phase == ToolSucceeded && (effect.Kind != "nonzero" || effect.Target != "7") || tc.phase != ToolSucceeded && effect.Kind != "" {
			t.Fatal("exit outcome and tool failure were conflated", effect)
		}
		if phase := event.ToolPhase(); phase != tc.phase {
			t.Fatal(tc.status, phase, tc.phase)
		}
	}
	if phase := (Event{Kind: "command_finished"}).ToolPhase(); phase != ToolUnknown {
		t.Fatal(phase)
	}
}
