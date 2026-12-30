// Purpose: Verify queued preview budgets and row release.
// Pattern: Feature-level behavior tests.
// Usage: go test ./internal/tui/composer/queue.
// Related: internal/tui/composer/queue/projection.go, internal/tui/composer/queue/state.go.
package queue

import (
	"strings"
	"testing"

	requestinput "github.com/keonho-kim/meca/internal/commands/input"
	"github.com/keonho-kim/meca/internal/locale"
)

func TestProjectionReleasesRemovedRows(t *testing.T) {
	var projection Projection
	redact := func(text string) string { return text }
	messages := []requestinput.Request{{Text: "first"}, {Text: "second"}, {Text: "third"}}
	projection.Prepare(messages, locale.English, 0, redact)
	retained := projection.Entries
	projection.Prepare(messages[:1], locale.English, 0, redact)
	for _, row := range retained[1:] {
		if row.source != "" || row.Block.Text != "" {
			t.Fatal("removed queue row retained source or display references")
		}
	}
	projection.Prepare(nil, locale.English, 0, redact)
	if projection.Entries != nil || retained[0].source != "" || retained[0].Block.Text != "" {
		t.Fatal("empty queue retained projection storage")
	}
}

func TestQueuedPreviewByteBudgetPreservesSource(t *testing.T) {
	body := strings.Repeat("line\n", 10000)
	requests := []requestinput.Request{requestinput.Capture(body, nil)}
	var projection Projection
	projection.Prepare(requests, locale.English, 0, func(text string) string { return text })
	if len(projection.Entries[0].Block.Text) > 4096 || requests[0].Text != body {
		t.Fatal("queue display duplicates or changes the large editable source")
	}
}
