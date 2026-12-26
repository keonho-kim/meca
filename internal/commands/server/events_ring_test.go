// Purpose: Preserve replay ordering across physical ring wrap and byte-budget eviction.
// Pattern: Bounded event log regression test.
// Usage: go test ./internal/commands/server -run TestRingReplay.
// Related: internal/commands/server/events.go.
package server

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"testing/synctest"

	"github.com/keonho-kim/meca/internal/agent/record"
	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	"github.com/keonho-kim/meca/internal/diagnostics/fault"
)

func TestRingReplaySharedWaiters(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		reader, writer := detailFixture(nil, nil), detailFixture(nil, nil)
		defer writer.Close()
		writer.feed = reader.feed
		writer.options.WorkspaceID = "other"
		// Decimal cursors accept leading zeros. Waiting must compare the parsed
		// position, even when its spelling differs from the emitted cursor.
		cursor := reader.State().Cursor + "0"
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		var canceled, err error
		var batch Batch
		go func() { _, canceled = reader.Next(ctx, cursor) }()
		go func() { batch, err = reader.Next(t.Context(), cursor) }()
		synctest.Wait()
		cancel()
		synctest.Wait()
		if !errors.Is(canceled, context.Canceled) {
			t.Fatal("canceled observer kept waiting", canceled)
		}
		writer.notice("", "settings_changed")
		synctest.Wait()
		if err != nil || len(batch.Events) != 1 || batch.Events[0].Workspace != "other" {
			t.Fatal("other workspace failed to wake remaining observer", batch, err)
		}
		if err := reader.Close(); err != nil {
			t.Fatal(err)
		}
		final, err := reader.Next(t.Context(), batch.Events[0].Cursor)
		if err != nil || len(final.Events) != 1 || final.Events[0].Record.Kind != "session_closed" {
			t.Fatal("lost terminal event", final, err)
		}
		if _, err := reader.Next(t.Context(), final.Events[0].Cursor); fault.Code(err) != diag.Unavailable {
			t.Fatal("closed service accepted an idle waiter", err)
		}
	})
}

func TestRingReplayPreservesOrderAcrossWrapAndEviction(t *testing.T) {
	for _, size := range []int{0, maxTextBytes} {
		t.Run(fmt.Sprint(size), func(t *testing.T) {
			s, _ := projectionFixture()
			const total = maxEvents + 100
			cursor := ""
			for i := range total {
				s.publish(Event{Record: record.Event{Kind: "progress", Text: fmt.Sprintf("%d:", i) + strings.Repeat("x", size)}})
				if i == total-40 {
					cursor = s.feed.cursor()
				}
			}
			next := total - 39
			for next < total {
				batch, err := s.Replay(cursor)
				if err != nil || batch.Snapshot != nil || len(batch.Events) == 0 {
					t.Fatal("retained cursor lost", batch, err)
				}
				for _, event := range batch.Events {
					if !strings.HasPrefix(event.Record.Text, fmt.Sprintf("%d:", next)) {
						t.Fatal("ring reordered events", next, event.Record.Text[:min(16, len(event.Record.Text))])
					}
					next++
					cursor = event.Cursor
				}
			}
			if s.feed.count > maxEvents || s.feed.bytes > maxEventBytes {
				t.Fatal("ring exceeded retention bounds")
			}
		})
	}
}
