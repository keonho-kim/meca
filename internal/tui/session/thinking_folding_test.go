// Purpose: Verify reasoning folding applies immediately and preserves live text, originals and tool controls.
// Pattern: Terminal behavior tests over an isolated session.
// Usage: go test ./internal/tui/session -run TestThinkingFold.
// Related: internal/tui/session/thinking_folding.go, internal/tui/session/chat_projection.go.
package session

import (
	"context"
	"strings"
	"testing"

	"github.com/gdamore/tcell/v3"

	runrecord "github.com/keonho-kim/meca/internal/agent/record"
	"github.com/keonho-kim/meca/internal/agent/work"
	"github.com/keonho-kim/meca/internal/tui/viewport"
)

func TestThinkingFold(t *testing.T) {
	a := fixture(t)
	a.team.mode = work.Swarm
	a.screen.SetSize(180, 32)
	a.work.state = workerAgent
	const thought = "Reasoning source that must remain available."
	a.receiveRuntime(&runrecord.Event{Kind: "stream", Thinking: thought})
	a.render()
	if !strings.Contains(strings.Join(screenRows(a, 32), "\n"), thought) {
		t.Fatal("the Swarm board hid the live parent reasoning")
	}
	a.press(tcell.KeyCtrlG)
	if keymapLabels(t, a)["Ctrl+G"] != "추론 접기: 켜짐" {
		t.Fatal("Ctrl+G did not enable and advertise thinking folding")
	}
	a.render()
	shown := strings.Join(screenRows(a, 32), "\n")
	if strings.Contains(shown, thought) || !strings.Contains(shown, "추론 · 접힘") || !a.work.state.agent() {
		t.Fatal("folding did not hide ongoing reasoning or interrupted the request")
	}
	a.receiveRuntime(&runrecord.Event{Kind: "stream", Thinking: thought, Text: "Visible answer"})
	a.render()
	screen := strings.Join(screenRows(a, 32), "\n")
	if strings.Contains(screen, thought) || !strings.Contains(screen, "추론 · 접힘") || !strings.Contains(screen, "Visible answer") {
		t.Fatal("reasoning did not fold when the answer started:", screen)
	}
	a.receiveRuntime(&runrecord.Event{Kind: "thinking", Thinking: thought})
	a.chat.output.AppendBlock(viewport.Block{Text: "Completion statistics", Thinking: true})
	a.chat.output.AppendBlock(viewport.Block{Summary: "Tool summary", Details: "Tool details"})
	a.keyEvent(tcell.NewEventKey(tcell.KeyCtrlO, "", tcell.ModCtrl|tcell.ModShift))
	if !a.chat.output.Collapsed {
		t.Fatal("Ctrl+Shift+O was confused with Ctrl+O")
	}
	a.press(tcell.KeyCtrlO)
	a.render()
	screen = strings.Join(screenRows(a, 32), "\n")
	if strings.Contains(screen, thought) || !strings.Contains(screen, "Completion statistics") || !strings.Contains(screen, "Tool details") {
		t.Fatal("reasoning and tool folding affected each other's content:", screen)
	}
	a.press(tcell.KeyCtrlG)
	a.render()
	screen = strings.Join(screenRows(a, 32), "\n")
	if !strings.Contains(screen, thought) || keymapLabels(t, a)["Ctrl+G"] != "추론 접기: 꺼짐" || a.chat.output.Collapsed {
		t.Fatal("unfolding lost original reasoning or changed tool folding")
	}
}

func TestThinkingFoldAtCompletionAndInterruption(t *testing.T) {
	for _, interrupted := range []bool{false, true} {
		a := screenFixture(t)
		a.chat.output.SetThinkingCollapsed(true)
		a.receiveRuntime(&runrecord.Event{Kind: "stream", Thinking: thinkingMarkdown})
		if interrupted {
			a.work.state = workerAgentStopping
			a.receive(notice{Done: true, Err: context.Canceled})
		} else {
			a.receiveRuntime(&runrecord.Event{Kind: "thinking", Thinking: thinkingMarkdown})
		}
		block := a.chat.output.Blocks[0]
		if block.Text != "추론 · 접힘" || block.Details != thinkingMarkdown || a.chat.output.HasDetails() {
			t.Fatal("finished reasoning lost its original or became a tool result")
		}
		a.chat.output.SetThinkingCollapsed(false)
		checkThinkingMarkdown(t, a)
	}
}

func TestThinkingFoldIndependentOfAnswerContent(t *testing.T) {
	a := screenFixture(t)
	a.work.state = workerAgent
	a.chat.output.SetThinkingCollapsed(true)
	for _, prefix := range []string{"\n", "\n \t", "\n \t\u2003"} {
		a.receiveRuntime(&runrecord.Event{Kind: "stream", Thinking: thinkingMarkdown, Text: prefix})
		a.render()
		shown := strings.Join(screenRows(a, 24), "\n")
		if !strings.Contains(shown, "추론 · 접힘") || strings.Contains(shown, "Review") {
			t.Fatal("folding waited for answer content:", shown)
		}
	}
	a.receiveRuntime(&runrecord.Event{Kind: "stream", Thinking: thinkingMarkdown, Text: "\n\nAnswer"})
	a.render()
	shown := strings.Join(screenRows(a, 24), "\n")
	if !strings.Contains(shown, "추론 · 접힘") || !strings.Contains(shown, "Answer") {
		t.Fatal("answer content changed folded reasoning or disappeared")
	}
	// Replacement snapshots preserve the selected fold state without an answer.
	a.receiveRuntime(&runrecord.Event{Kind: "stream", Thinking: thinkingMarkdown, Text: "\u2003\n"})
	a.render()
	if !strings.Contains(strings.Join(screenRows(a, 24), "\n"), "추론 · 접힘") {
		t.Fatal("replacement snapshot expanded reasoning")
	}
	a.receiveRuntime(&runrecord.Event{Kind: "stream", Thinking: "\n\t", Text: "Answer"})
	a.render()
	if strings.Contains(strings.Join(screenRows(a, 24), "\n"), "추론 · 접힘") {
		t.Fatal("whitespace-only reasoning manufactured a folded section")
	}
}

func TestThinkingFoldStreaming(t *testing.T) {
	a := fixture(t)
	a.work.state = workerAgent
	a.receiveRuntime(&runrecord.Event{Kind: "stream", Thinking: thinkingMarkdown})
	checkThinkingMarkdown(t, a)
	a.press(tcell.KeyCtrlG)
	a.render()
	shown := strings.Join(screenRows(a, 24), "\n")
	if !strings.Contains(shown, "추론 · 접힘") || strings.Contains(shown, "Review") {
		t.Fatal("Ctrl+G did not immediately fold active reasoning:", shown)
	}
	updated := thinkingMarkdown + "\n\nNext reasoning chunk."
	a.receiveRuntime(&runrecord.Event{Kind: "stream", Thinking: updated})
	a.render()
	shown = strings.Join(screenRows(a, 24), "\n")
	if !strings.Contains(shown, "추론 · 접힘") || strings.Contains(shown, "Next reasoning chunk.") {
		t.Fatal("streaming expanded folded reasoning:", shown)
	}
	a.press(tcell.KeyCtrlG)
	checkThinkingMarkdown(t, a)
	shown = strings.Join(screenRows(a, 24), "\n")
	if !strings.Contains(shown, "Next reasoning chunk.") || a.chat.thinking != updated || !a.work.state.agent() {
		t.Fatal("unfolding lost streamed reasoning or changed execution:", shown)
	}
}
