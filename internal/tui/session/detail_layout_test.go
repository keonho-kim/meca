// Purpose: Verify deferred originals keep input responsive and release obsolete worker results.
// Pattern: Virtual terminal tests with publication held at an owned channel boundary.
// Usage: go test -race ./internal/tui/session -run TestDetailLayout.
// Related: internal/tui/session/detail_layout.go, internal/tui/session/tool_details.go.
package session

import (
	"strings"
	"testing"
	"time"

	runrecord "github.com/keonho-kim/meca/internal/agent/record"
	"github.com/keonho-kim/meca/internal/tui/viewport"
)

func receiveLayoutResult(t *testing.T, a *app) {
	t.Helper()
	select {
	case result := <-a.events:
		if result.Detail == nil || result.Detail.layout == nil {
			t.Fatal("detail slot did not publish its layout result")
		}
		a.receive(result)
	case <-time.After(5 * time.Second):
		t.Fatal("layout calculation did not return")
	}
}

func TestDetailLayoutKeepsInputResponsive(t *testing.T) {
	for _, reasoning := range []bool{false, true} {
		a := screenFixture(t)
		a.events = make(chan notice)
		a.work.state = workerAgent
		text := strings.Repeat("한글 👩‍💻 output with `code`.\n\n", 1024) + "LATEST_RESULT"
		if reasoning {
			a.chat.output.AutoCollapseThinking = false
			a.receiveRuntime(&runrecord.Event{Kind: "stream", Thinking: text})
		} else {
			a.chat.output.Collapsed = false
			a.chat.output.AppendBlock(viewport.Block{Summary: "tool summary", Details: text})
		}
		a.render()
		if a.chat.details.layout == nil || !strings.Contains(strings.Join(screenRows(a, 24), "\n"), "불러오는 중") {
			t.Fatal("cold original blocked the frame instead of requesting preparation")
		}
		a.runes("draft")
		a.render()
		if a.compose.editor.String() != "draft" || a.chat.details.abandoned {
			t.Fatal("preparation blocked input or replaced unchanged work")
		}
		receiveLayoutResult(t, a)
		a.render()
		if !strings.Contains(strings.Join(screenRows(a, 24), "\n"), "LATEST_RESULT") || a.compose.editor.String() != "draft" {
			t.Fatal("prepared source was not shown or input was lost")
		}
		if reasoning {
			a.receiveRuntime(&runrecord.Event{Kind: "stream", Thinking: text + "\n\nAFTER_PREPARATION"})
			a.render()
			if a.chat.details.cancel != nil || !strings.Contains(strings.Join(screenRows(a, 24), "\n"), "AFTER_PREPARATION") {
				t.Fatal("prepared live source lost its incremental stream")
			}
		}
	}
}

func TestDetailLayoutReopenRejectsAbandonedSource(t *testing.T) {
	a := screenFixture(t)
	a.events = make(chan notice)
	a.chat.output.Collapsed = false
	text := strings.Repeat("original output\n", 4096)
	a.chat.output.AppendBlock(viewport.Block{Summary: "tool summary", Details: text + "OLD_RESULT"})
	a.render()
	a.toggleToolDetails()
	a.chat.output.Update(a.chat.output.Next, viewport.Block{Summary: "tool summary", Details: text + "NEW_RESULT"})
	a.toggleToolDetails()
	a.render()
	if !a.chat.details.abandoned {
		t.Fatal("reopening overlapped the abandoned calculation")
	}
	receiveLayoutResult(t, a)
	settleVisibleDetails(t, a)
	shown := strings.Join(screenRows(a, 24), "\n")
	if !strings.Contains(shown, "NEW_RESULT") || strings.Contains(shown, "OLD_RESULT") || a.chat.output.Blocks[0].Details != text+"NEW_RESULT" {
		t.Fatal("reopening applied an obsolete original:", shown)
	}
}

func TestDetailLayoutResizeAndViewSwitchCancel(t *testing.T) {
	a := screenFixture(t)
	a.events = make(chan notice)
	a.chat.output.Collapsed = false
	a.chat.output.AppendBlock(viewport.Block{Summary: "summary", Details: strings.Repeat("한글 👩‍💻\twords\n", 4096) + "LATEST_RESULT"})
	a.render()
	a.screen.SetSize(40, 24)
	a.render()
	if !a.chat.details.abandoned {
		t.Fatal("resize retained calculation for the old width")
	}
	receiveLayoutResult(t, a)
	settleVisibleDetails(t, a)
	if !strings.Contains(strings.Join(screenRows(a, 24), "\n"), "LATEST_RESULT") {
		t.Fatal("resized view lost its original")
	}
	a.screen.SetSize(60, 24)
	a.render()
	a.page = "model"
	a.render()
	if !a.chat.details.abandoned {
		t.Fatal("view switch did not cancel hidden work")
	}
	receiveLayoutResult(t, a)
	if a.chat.details.cancel != nil {
		t.Fatal("abandoned worker kept its exclusive slot")
	}
}

func TestDetailLayoutHiddenViewportCancels(t *testing.T) {
	a := screenFixture(t)
	a.events = make(chan notice)
	a.chat.output.Collapsed = false
	a.chat.output.AppendBlock(viewport.Block{Summary: "summary", Details: strings.Repeat("original output\n", 4096)})
	a.render()
	a.screen.SetSize(8, 3)
	a.render()
	if !a.chat.details.abandoned || a.chat.chatProjection.layout.Count() != 0 {
		t.Fatal("hidden viewport retained its calculation or display")
	}
	receiveLayoutResult(t, a)
	if a.chat.details.cancel != nil || a.chat.output.Blocks[0].Details == "" {
		t.Fatal("cancellation retained the worker slot or discarded the original")
	}
}
