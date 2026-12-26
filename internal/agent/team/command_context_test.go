// Purpose: Preserve every active sibling command in compact shared context after individual completions.
// Pattern: Room observation regression test.
// Usage: go test ./internal/agent/team -run TestContextIncludesEveryActiveCommand.
// Related: internal/agent/team/command_status.go, internal/agent/team/work_context.go.
package team

import (
	"fmt"
	"strings"
	"testing"

	"github.com/keonho-kim/meca/internal/agent/model"
	runrecord "github.com/keonho-kim/meca/internal/agent/record"
	toolapi "github.com/keonho-kim/meca/internal/agent/tool"
)

func TestContextIncludesEveryActiveCommand(t *testing.T) {
	r := testRoom(t)
	p := &Peer{ID: "Hana", room: r}
	for i := range 16 {
		id := fmt.Sprintf("cmd_%d", i)
		op := &toolapi.Operation{Name: "execute_command", Status: "tool_succeeded", Command: fmt.Sprintf("go test ./pkg%02d", i), Process: &toolapi.ProcessOutcome{CommandID: id, Status: "running"}}
		if err := p.Emit(runrecord.Event{Kind: "tool_succeeded", Operation: op}); err != nil {
			t.Fatal(err)
		}
	}
	other := &Peer{ID: "Ren", room: r}
	text := other.ContextObservations(nil).Text
	if strings.Contains(text, "cmd_") {
		t.Fatal("private command ID exposed to another peer")
	}
	for i := range 16 {
		if !strings.Contains(text, fmt.Sprintf("go test ./pkg%02d", i)) {
			t.Fatalf("active sibling missing: %s", text)
		}
	}
	op := &toolapi.Operation{Name: "execute_command", Status: "tool_succeeded", Process: &toolapi.ProcessOutcome{CommandID: "cmd_0", Status: "exited"}}
	if err := p.Emit(runrecord.Event{Kind: "command_finished", Operation: op}); err != nil {
		t.Fatal(err)
	}
	text = other.ContextObservations(nil).Text
	for i := 1; i < 16; i++ {
		if !strings.Contains(text, fmt.Sprintf("go test ./pkg%02d", i)) {
			t.Fatalf("completed sibling erased another command: %s", text)
		}
	}
}

func TestCommandCoverageRequiresOwnAvailableResult(t *testing.T) {
	r := testRoom(t)
	a, b := &Peer{ID: "Hana", room: r}, &Peer{ID: "Ren", room: r}
	ref := &runrecord.EventReference{Session: "hana", Sequence: 17, Shared: "b1"}
	const command = "go test ./api"
	op := &toolapi.Operation{Name: "execute_command", Status: "tool_succeeded", Command: command,
		Process: &toolapi.ProcessOutcome{CommandID: "one", Status: "running"}}
	event := runrecord.Event{Kind: "tool_succeeded", Operation: op, Reference: ref}
	history := []model.Message{
		{Role: "assistant", Calls: []toolapi.Call{{Name: "codemode", ID: "call"}}},
		{Role: "tool", ToolName: "codemode", ToolCallID: "call", Content: "check complete",
			Evidence: &model.Evidence{Sources: []string{toolapi.HistoryCall(ref.Sequence)}, Checks: []model.CheckResult{{Exit: 0}}}},
	}
	if err := a.Emit(event); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(a.ContextObservations(history).Text, command) {
		t.Fatal("lost active command")
	}
	op.Process.Status = "exited"
	if err := a.Emit(event); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(a.ContextObservations(history).Text, command) {
		t.Fatal("owner received the same completed command twice")
	}
	if !strings.Contains(b.ContextObservations(history).Text, command) {
		t.Fatal("another session's local result hid a shared command")
	}
	for _, missing := range [][]model.Message{nil, history[1:]} {
		if !strings.Contains(a.ContextObservations(missing).Text, command) {
			t.Fatal("compaction or an orphaned result hid a command")
		}
	}
	history[1].Evidence.Sources = []string{toolapi.HistoryCall(ref.Sequence + 1)}
	if !strings.Contains(a.ContextObservations(history).Text, command) {
		t.Fatal("a different result hid the command")
	}
}

func TestLatestCommandSurvivesHandoffUntilWorkspaceChanges(t *testing.T) {
	r := testRoom(t)
	a, b := &Peer{ID: "Hana", room: r}, &Peer{ID: "Ren", room: r}
	const command = "go test ./api"
	op := &toolapi.Operation{Name: "execute_command", Status: "tool_succeeded", Command: command,
		Process: &toolapi.ProcessOutcome{CommandID: "one", Status: "exited"}}
	ref := &runrecord.EventReference{Session: "hana", Sequence: 17, Shared: "b1"}
	if err := a.Emit(runrecord.Event{Kind: "tool_succeeded", Operation: op, Reference: ref}); err != nil {
		t.Fatal(err)
	}
	if again, err := a.AfterAnswer(r.ctx, "API review complete"); err != nil || again {
		t.Fatal(again, err)
	}
	if batch, err := b.Inbox(r.ctx); err != nil || !batch.Reconsider || len(batch.Messages) != 1 {
		t.Fatal("unexpected handoff", batch, err)
	}
	b.BeginDecision()
	if text := b.ContextObservations(nil).Text; strings.Count(text, command) != 1 || !strings.Contains(text, ref.Shared) {
		t.Fatal("final peer did not receive the shared check", text)
	}
	edit := &toolapi.Operation{Name: "write_file", Status: "tool_succeeded", Changes: []toolapi.FileChange{{Path: "/project/api.go", Action: "modified"}}}
	if err := b.Emit(runrecord.Event{Kind: "tool_succeeded", Operation: edit}); err != nil {
		t.Fatal(err)
	}
	if _, err := b.Inbox(r.ctx); err != nil {
		t.Fatal(err)
	}
	b.BeginDecision()
	if strings.Contains(b.ContextObservations(nil).Text, command) {
		t.Fatal("workspace change retained a stale successful check")
	}
}
