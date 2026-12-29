// Purpose: Preserve reading anchors, Unicode copy fragments and resource bounds for deferred windows.
// Pattern: Differential window and retention contracts.
// Usage: go test ./internal/tui/viewport -run TestDeferred.
// Related: internal/tui/viewport/deferred.go, internal/tui/viewport/layout_request.go.
package viewport

import (
	"strings"
	"testing"
)

func TestScrollKeepsVisibleThoughtsReady(t *testing.T) {
	v := View{Follow: true, Loading: "Loading"}
	for range 90 {
		v.AppendBlock(Block{Markdown: true, Thinking: true, Reasoning: true, Details: strings.Repeat("**visible** thought ", 14), Summary: "folded"})
	}
	var tr Transcript
	tr.Prepare(48, &v, nil)
	for _, move := range []int{0, -1, -2, 1, 2} {
		tr.Scroll(&v, move, 10)
		tr.Prepare(48, &v, nil)
		for _, line := range tr.Window(tr.VisibleStart(10), 10) {
			if line.Text == "Loading" || line.Text == "…" {
				t.Fatal("scrolling replaced a visible thought with a placeholder")
			}
		}
	}
}

func TestDeferredPreparationKeepsReadingAnchor(t *testing.T) {
	view := View{Follow: false}
	text := strings.Repeat("**한글** 👩‍💻 and `code`\n\n", 4096)
	for range 3 {
		view.AppendBlock(Block{Summary: "summary", Details: text, Markdown: true})
	}
	view.AnchorID, view.AnchorRow = view.Blocks[1].ID, 3
	var transcript Transcript
	transcript.Prepare(40, &view, nil)
	transcript.Window(transcript.Start(&view, 8), 8)
	request := transcript.PendingLayout()
	if request == nil {
		t.Fatal("reading window did not request its original")
	}
	prepared, err := request.Prepare(t.Context())
	if err != nil || !transcript.ApplyLayout(prepared) {
		t.Fatal("could not prepare reading window", err)
	}
	transcript.Prepare(40, &view, nil)
	rows := transcript.Window(transcript.Start(&view, 8), 8)
	if view.Follow || rows[0].ID != view.AnchorID || rows[0].Row != view.AnchorRow {
		t.Fatal("resolving an estimated height moved the reading anchor")
	}
	view.ToggleDetails()
	view.ToggleDetails()
	transcript.Prepare(40, &view, nil)
	if view.AnchorID != view.Blocks[1].ID {
		t.Fatal("folding moved the reading target")
	}
}

func TestDeferredClippedCopyKeepsSoftWrapsAndGraphemes(t *testing.T) {
	text := strings.Repeat("한글 👩‍💻\t", 4096)
	block := Block{Text: text}
	rows := block.Window(20, 100, 4)
	want := make([]string, len(rows))
	for i, row := range rows {
		want[i] = row.Copy.Source[row.Copy.Row.Start:row.Copy.Row.End]
	}
	rows = cloneRows(rows)
	for i, row := range rows {
		fragment := row.Copy
		if len(fragment.Source) >= len(text) || fragment.Source[fragment.Row.Start:fragment.Row.End] != want[i] {
			t.Fatal("bounded copy changed graphemes or retained the full derived source")
		}
		if i > 0 && (rows[i-1].Copy.Source != fragment.Source || rows[i-1].Copy.Row.End != fragment.Row.Start || !rows[i-1].Copy.Row.Soft) {
			t.Fatal("rebased windows changed soft-wrap copy adjacency")
		}
	}
}

func TestDeferredToolFoldRestoresHeightAndReflows(t *testing.T) {
	text := strings.Repeat("output\n", 4096)
	view := View{}
	view.AppendBlock(Block{Summary: "summary", Details: text})
	block := &view.Blocks[0]
	height := block.Count(40)

	view.ToggleDetails()
	block.Count(40)
	view.ToggleDetails()
	if block.Count(40) != height || block.cacheBytes() != 0 {
		t.Fatal("tool expansion changed the height or retained parsed rows")
	}
	if block.Count(20) != (&Block{Text: text}).Count(20) {
		t.Fatal("resize reused a stale height")
	}
}

func TestDeferredFoldReleasesPreparedRows(t *testing.T) {
	view := View{Follow: true}
	text := strings.Repeat("**body** and `code`.\n\n", 4096)
	view.AppendBlock(Block{Summary: "summary", Details: text, Markdown: true})
	var transcript Transcript
	transcript.Prepare(40, &view, nil)
	transcript.Window(transcript.Start(&view, 8), 8)
	request := transcript.PendingLayout()
	prepared, err := request.Prepare(t.Context())
	if err != nil || !transcript.ApplyLayout(prepared) {
		t.Fatal("preparation failed", err)
	}
	transcript.Prepare(40, &view, nil)
	transcript.Window(transcript.Start(&view, 8), 8)
	if bytes := view.Blocks[0].cacheBytes(); bytes == 0 || bytes > displayCacheBudget {
		t.Fatal("visible preparation escaped its display budget", bytes)
	}
	view.ToggleDetails()
	transcript.Prepare(40, &view, nil)
	transcript.Window(transcript.Start(&view, 8), 8)
	block := &view.Blocks[0]
	if block.cacheBytes() > inlineFoldBytes || block.Details != text {
		t.Fatal("folding exceeded the display budget or lost source text")
	}
}

func TestDeferredFoldRecoversAnExposedReplyOffTheInputLoop(t *testing.T) {
	view := View{Follow: true, Collapsed: true}
	text := strings.Repeat("**reply** and `code`\n\n", 4096)
	view.AppendBlock(Block{Text: text, Markdown: true})
	view.AppendBlock(Block{Summary: "thinking", Details: strings.Repeat("thought\n", 200), Reasoning: true, Thinking: true})
	var transcript Transcript
	transcript.Prepare(40, &view, nil)
	transcript.Window(transcript.Start(&view, 8), 8)
	if view.Blocks[0].cacheBytes() != 0 {
		t.Fatal("offscreen reply did not release its rows")
	}
	view.SetThinkingCollapsed(true)
	transcript.Prepare(40, &view, nil)
	transcript.Window(transcript.Start(&view, 8), 8)
	request := transcript.PendingLayout()
	if request == nil {
		t.Fatal("folding synchronously recovered a newly exposed reply")
	}
	prepared, err := request.Prepare(t.Context())
	if err != nil || !transcript.ApplyLayout(prepared) {
		t.Fatal("folded tool preference rejected an ordinary reply", err)
	}
	transcript.Prepare(40, &view, nil)
	rows := transcript.Window(transcript.Start(&view, 8), 8)
	if rows[0].ID != view.Blocks[0].ID || transcript.PendingLayout() != nil {
		t.Fatal("reply recovery lost the reading window")
	}
}

func TestDeferredGrowingColdStreamKeepsKnownHeight(t *testing.T) {
	text := strings.Repeat("**paragraph** and `code`\n\n", 2048)
	block := Block{ID: 1, Text: text, Markdown: true}
	height := block.Count(40)
	block.releaseParsed()
	block.Text += "\n\nlatest"
	view := View{AnchorID: block.ID, AnchorRow: height - 4}
	var transcript Transcript
	transcript.Prepare(40, &view, []*Block{&block})
	if block.layout.total-block.layout.trim < height {
		t.Fatal("cold append shrank the already known prefix height")
	}
	transcript.Window(transcript.Start(&view, 4), 4)
	request := transcript.PendingLayout()
	if request == nil {
		t.Fatal("cold append was parsed on the input loop")
	}
	prepared, err := request.Prepare(t.Context())
	if err != nil || !transcript.ApplyLayout(prepared) {
		t.Fatal("could not prepare appended source", err)
	}
	transcript.Prepare(40, &view, []*Block{&block})
	rows := transcript.Window(transcript.Start(&view, 4), 4)
	if rows[0].ID != view.AnchorID || rows[0].Row != view.AnchorRow {
		t.Fatal("appended source moved the reading anchor")
	}
}
