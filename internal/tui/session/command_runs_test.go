// Purpose: Exercise compact command runs through the same terminal event loop as live work.
// Pattern: Transcript and interaction regressions.
// Usage: Run go test ./internal/tui/session -run TestCommandRuns.
// Related: internal/tui/viewport/commands.go, internal/tui/session/tool_activity.go.
package session

import (
	"strings"
	"testing"

	"github.com/keonho-kim/meca/internal/agent/record"
	"github.com/keonho-kim/meca/internal/agent/tool"
	"github.com/keonho-kim/meca/internal/tui/locale"
	"github.com/keonho-kim/meca/internal/tui/transcript"
	"github.com/keonho-kim/meca/internal/tui/viewport"
)

func TestCommandRuns(t *testing.T) {
	a := screenFixture(t)
	a.language = locale.English
	a.screen.SetSize(110, 32)
	send := func(kind, id, parent string) {
		name := "codemode"
		if parent != "" {
			name = "read_file"
		}
		a.receiveRuntime(&record.Event{Kind: kind, RunID: "r", Call: &tool.Call{ExecutionID: id, ParentExecutionID: parent, Name: name, Arguments: []byte(`{"path":"readme.txt"}`)}, Text: "detail"})
	}
	shown := func() string { a.render(); return strings.Join(screenRows(a, 32), "\n") }
	send("tool_started", "script", "")
	send("tool_started", "one", "script")
	send("tool_started", "two", "script")
	if s := shown(); !strings.Contains(s, "Running 2") || strings.Contains(s, "codemode") {
		t.Fatal(s)
	}
	send("tool_succeeded", "one", "script")
	if s := shown(); !strings.Contains(s, "Running 1") || !strings.Contains(s, "File reads · 1") {
		t.Fatal(s)
	}
	send("tool_failed", "two", "script")
	send("tool_failed", "script", "")
	if s := shown(); !strings.Contains(s, "File reads · 1") || !strings.Contains(s, "Failed 1") {
		t.Fatal(s)
	}
	a.receiveRuntime(&record.Event{Kind: "thinking", Thinking: "Reconsider"})
	send("tool_succeeded", "next", "")
	if s := shown(); !strings.Contains(s, "Command executed") || !strings.Contains(s, "Reconsider") || strings.Count(s, "›_") != 2 {
		t.Fatal(s)
	}
	send("tool_started", "last", "")
	if s := shown(); !strings.Contains(s, "Running 1  │  Completed 1/2") {
		t.Fatal(s)
	}
	send("tool_succeeded", "last", "")
	if s := shown(); !strings.Contains(s, "2 commands executed") {
		t.Fatal(s)
	}
	a.toggleToolDetails()
	if s := shown(); !strings.Contains(s, "readme.txt") {
		t.Fatal(s)
	}
	a.toggleToolDetails()
	if s := shown(); strings.Count(s, "›_") != 2 || strings.Contains(s, "readme.txt") {
		t.Fatal(s)
	}
}

func TestCommandLaunchIsNotPermanentActivity(t *testing.T) {
	call := &tool.Call{ExecutionID: "child", ParentExecutionID: "code", Name: "execute_command"}
	event := record.Event{Kind: "tool_succeeded", Call: call, Operation: &tool.Operation{Process: &tool.ProcessOutcome{Status: "running"}}}
	launch, _ := viewport.CommandOf(event)
	if s := viewport.CommandSummary([]viewport.Command{launch}, locale.English); strings.Contains(s, "Running") || !strings.Contains(s, "started") {
		t.Fatal(s)
	}
	event.Kind = "command_finished"
	event.Operation.Status = "tool_succeeded"
	event.Operation.Process.Status = "exited"
	done, _ := viewport.CommandOf(event)
	if s := viewport.CommandSummary([]viewport.Command{launch, done, launch}, locale.English); !strings.Contains(s, "Command executed") || strings.Contains(s, "started") {
		t.Fatal(s)
	}
}

func TestCommandRunsRestoredWithPeerBoundaries(t *testing.T) {
	a := screenFixture(t)
	a.language = locale.English
	f := transcript.Formatter{Language: a.language, Redact: a.opts.Vault.Redact}
	for i, agent := range []string{"A", "A", "B", "A"} {
		e := record.Event{Kind: "tool_succeeded", RunID: "r", Agent: agent, Call: &tool.Call{Name: "codemode", ExecutionID: string(rune('a' + i))}, Reference: &record.EventReference{}}
		for _, b := range f.Event(e) {
			a.chat.output.AppendBlock(b)
		}
	}
	a.render()
	if s := strings.Join(screenRows(a, 22), "\n"); strings.Count(s, "›_") != 3 || !strings.Contains(s, "2 commands executed") {
		t.Fatal(s)
	}
}

func TestCommandRunsOnlyExpandVisibleAndFuture(t *testing.T) {
	a := screenFixture(t)
	a.language = locale.English
	a.screen.SetSize(94, 22)
	call := func(id string) {
		a.receiveRuntime(&record.Event{Kind: "tool_succeeded", RunID: "r", Call: &tool.Call{Name: "codemode", ExecutionID: id, Arguments: []byte(`{"code":"` + id + `"}`)}, Text: "done"})
	}
	call("old")
	a.chat.output.Append(strings.Repeat("Earlier work\n", 32), false)
	call("here")
	a.chat.output.Append("Next thought", true)
	call("other")
	a.render()
	click := func() {
		for j, l := range a.chat.chatVisible {
			if l.Role == viewport.CommandLine {
				drag(a, 4, a.scrollbar.y+j, 4, a.scrollbar.y+j)
				a.render()
				return
			}
		}
		t.Fatal("missing command row")
	}
	click()
	if !a.chat.output.ToolExpanded(3) || a.chat.output.ToolExpanded(5) || !a.chat.output.Collapsed {
		t.Fatal("click should affect only its row")
	}
	click()
	if a.chat.output.ToolExpanded(3) {
		t.Fatal("click should close an expanded group")
	}
	a.toggleToolDetails()
	a.chat.output.Append("New decision", true)
	call("new")
	a.render()
	if a.chat.output.ToolExpanded(1) || !a.chat.output.ToolExpanded(3) || !a.chat.output.ToolExpanded(5) || !a.chat.output.ToolExpanded(7) {
		t.Fatal("keyboard scope must include visible and future calls only")
	}
	a.toggleToolDetails()
	a.chat.output.Append("Later", true)
	call("last")
	if a.chat.output.ToolExpanded(9) {
		t.Fatal("future calls stayed open after toggling off")
	}
}

func TestDelegationUsesActionLabel(t *testing.T) {
	a := screenFixture(t)
	a.language = locale.English
	for _, name := range []string{"delegate", "browser_action", "view_image", "codemode"} {
		parent := "script"
		id := name
		if name == "codemode" {
			parent = ""
			id = "script"
		}
		a.receiveRuntime(&record.Event{Kind: "tool_succeeded", RunID: "r", Call: &tool.Call{ExecutionID: id, ParentExecutionID: parent, Name: name, Arguments: []byte("{}")}})
	}
	a.render()
	shown := strings.Join(screenRows(a, 22), "\n")
	if !strings.Contains(shown, "Work delegated") || !strings.Contains(shown, "Browser actions · 1") || !strings.Contains(shown, "Image views · 1") {
		t.Fatal(shown)
	}
}

func TestControlSummaryUsesTheAffectedWork(t *testing.T) {
	a := screenFixture(t)
	a.language = locale.Korean
	send := func(name, id, parent string, effect tool.Effect) {
		a.receiveRuntime(&record.Event{Kind: "tool_succeeded", RunID: "r", Effect: &effect, Call: &tool.Call{Name: name, ExecutionID: id, ParentExecutionID: parent, Arguments: []byte("{}")}})
	}
	send("delegate", "a", "root", tool.Effect{Kind: "delegated", Count: 4})
	send("resume_task", "b", "root", tool.Effect{Kind: "resumed", Target: "#3"})
	send("stop", "s", "code", tool.Effect{Kind: "stopRequested", Target: "#2"})
	send("codemode", "code", "", tool.Effect{Kind: "stopped", Target: "#2"})
	a.screen.SetSize(160, 22)
	a.render()
	shown := strings.Join(screenRows(a, 21), "\n")
	for _, text := range []string{"하위 작업 4개", "#3 작업을 재개", "#2 작업을 중지"} {
		if !strings.Contains(shown, text) || strings.Contains(shown, "중지를 요청") {
			t.Fatal(shown)
		}
	}
}
