// Purpose: Verify memory updates preserve terminal input, selection and scrolling.
// Pattern: Virtual terminal rendering tests.
// Usage: go test ./internal/tui/session -run TestMemoryHeader.
// Related: internal/tui/session/render_header.go, internal/tui/view/tokens.go, internal/tui/session/text_selection.go.
package session

import "testing"

func TestMemoryHeaderPreservesInputSelectionAndScroll(t *testing.T) {
	a := screenFixture(t)
	a.compose.editor.Set("draft text")
	a.chat.output.Append("kept transcript\n", false)
	a.chat.output.Follow = false
	a.render()
	r := a.inputRegion
	drag(a, 2, r.y, 6, r.y)
	a.render()
	selected := a.textSelection.Text()
	_, style, _ := a.screen.Get(2, r.y)
	visible := &a.chat.chatVisible[0]
	a.memory.read = func() (uint64, error) { return 42 << 20, nil }
	a.memory.sample(a.language)
	a.renderHeader()
	_, refreshedStyle, _ := a.screen.Get(2, r.y)
	if !a.textSelection.Active() || selected != a.textSelection.Text() || style != refreshedStyle ||
		a.compose.editor.String() != "draft text" || a.inputRegion.editor != r.editor ||
		a.chat.output.Follow || visible != &a.chat.chatVisible[0] {
		t.Fatal("memory refresh changed selection, input or transcript projection")
	}
	// The preserved source mapping must still support an actual subsequent edit.
	if !a.deleteSelection() || a.compose.editor.String() != " text" {
		t.Fatal("memory refresh invalidated selected input coordinates")
	}
}

func TestMemoryHeaderPreservesSettingsAndResizePrompt(t *testing.T) {
	a := screenFixture(t)
	a.openModel()
	for _, size := range [][2]int{{8, 3}, {80, 5}, {98, 24}} {
		a.screen.SetSize(size[0], size[1])
		a.render()
		want := screenLine(a.screen, 0, size[0])
		a.memory.read = func() (uint64, error) { return 42 << 20, nil }
		a.memory.sample(a.language)
		a.renderHeader()
		if got := screenLine(a.screen, 0, size[0]); got != want {
			t.Fatalf("%v: memory refresh replaced the active dashboard header: %q -> %q", size, want, got)
		}
	}
}
