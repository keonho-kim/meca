// Purpose: Verify visible history, timeline heads and presentation order.
// Pattern: Feature-level behavior tests.
// Usage: go test ./internal/storage/sqlite.
// Related: internal/storage/sqlite/timeline.go, internal/storage/sqlite/display_page.go, internal/storage/history/display.go.
package sqlite

import (
	"context"
	"strings"
	"testing"

	"github.com/keonho-kim/meca/internal/agent/media"
	modelapi "github.com/keonho-kim/meca/internal/agent/model"
	runrecord "github.com/keonho-kim/meca/internal/agent/record"
	"github.com/keonho-kim/meca/internal/storage/history"
)

func TestTimeline(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()
	session := s.Session()
	if err := s.AppendMessage(ctx, session.ID, modelapi.Message{Role: "user", Content: "fix"}); err != nil {
		t.Fatal(err)
	}
	if err := s.RecordEvent(ctx, session.ID, runrecord.Event{Kind: "progress", Text: "Reading file"}); err != nil {
		t.Fatal(err)
	}
	if err := s.AppendMessage(ctx, session.ID, modelapi.Message{Role: "assistant", Content: "done"}); err != nil {
		t.Fatal(err)
	}
	rows, cursor, err := s.Timeline(ctx, session.ID, 0, 2)
	if err != nil || len(rows) != 2 || rows[0].Kind != "event" || rows[1].Kind != "message" {
		t.Fatalf("page: %+v %v", rows, err)
	}
	rows, _, err = s.Timeline(ctx, session.ID, cursor, 2)
	if err != nil || len(rows) != 1 || rows[0].Message.Content != "fix" {
		t.Fatalf("older page: %+v %v", rows, err)
	}
}

func TestTimelineHeadMatchesVisibleHistory(t *testing.T) {
	s := testStore(t)
	ctx, session := t.Context(), s.Session().ID
	if head, err := s.TimelineHead(ctx, session); err != nil || head != 0 {
		t.Fatalf("empty history boundary: %d, %v", head, err)
	}
	for _, role := range []string{"user", "system"} {
		if err := s.AppendMessage(ctx, session, modelapi.Message{Role: role, Content: role + " content"}); err != nil {
			t.Fatal(err)
		}
	}
	rows, _, err := s.TimelineSummaries(ctx, session, 0, 32, history.ReadBounds{})
	if err != nil {
		t.Fatal(err)
	}
	head, err := s.TimelineHead(ctx, session)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 || head != rows[0].Sequence {
		t.Fatalf("unreachable watermark %d: %v", head, rows)
	}
}

func TestRegressionImageOnlyVisibleInHistory(t *testing.T) {
	s := testStore(t)
	picture, err := media.New("shot.png", "image/png", "png", 8, 8, []byte("snapshot"))
	if err != nil {
		t.Fatal(err)
	}
	if err := s.AppendMessage(t.Context(), s.Session().ID, modelapi.Message{Role: "user", Images: []media.Image{picture}}); err != nil {
		t.Fatal(err)
	}
	rows, _, err := s.TimelineSummaries(t.Context(), s.Session().ID, 0, 32, history.ReadBounds{MaxBytes: 32 << 20, TextBytes: 16 << 10})
	if err != nil || len(rows) != 1 {
		t.Fatalf("stored image-only message history rows=%d error=%v", len(rows), err)
	}
}

func TestRegressionLargeMessageHistoryPreview(t *testing.T) {
	s := testStore(t)
	if err := s.AppendMessage(t.Context(), s.Session().ID, modelapi.Message{Role: "assistant", Content: strings.Repeat("a", 33<<20)}); err != nil {
		t.Fatal(err)
	}
	rows, _, err := s.TimelineSummaries(t.Context(), s.Session().ID, 0, 1, history.ReadBounds{MaxBytes: 32 << 20, TextBytes: 16 << 10})
	if err != nil || len(rows) != 1 {
		t.Fatalf("16 KiB history preview of valid 33 MiB message: rows=%d error=%v", len(rows), err)
	}
}

func TestPresentationSurvivesHistoryProjection(t *testing.T) {
	s := testStore(t)
	id := "request.00000000000000000001"
	if err := s.Commit(t.Context(), s.Session().ID, []runrecord.Entry{
		{Event: &runrecord.Event{Kind: "thinking", Thinking: "Reason", Presentation: id}},
		{Message: &modelapi.Message{Role: "assistant", Content: "Answer", Presentation: id}},
	}); err != nil {
		t.Fatal(err)
	}
	for _, bounds := range []history.ReadBounds{{}, {MaxBytes: 16384, TextBytes: 4096}} {
		rows, _, err := s.TimelineSummaries(t.Context(), s.Session().ID, 0, 20, bounds)
		if err != nil || len(rows) != 2 {
			t.Fatalf("history: %+v %v", rows, err)
		}
		if rows[0].Event.Presentation != id || rows[1].Message.Presentation != id {
			t.Fatalf("lost display identity: %+v", rows)
		}
	}
}
