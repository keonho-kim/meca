// Purpose: Preserve image snapshots through content storage while keeping terminal and summary projections small.
// Pattern: Session repository integration tests.
// Usage: go test ./internal/storage/sqlite -run TestImage.
// Related: internal/storage/sqlite/image_boundary.go, internal/storage/sqlite/timeline.go.
package sqlite

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/keonho-kim/meca/internal/agent/media"
	modelapi "github.com/keonho-kim/meca/internal/agent/model"
	toolapi "github.com/keonho-kim/meca/internal/agent/tool"
)

func TestImagePersistenceCompactionAndDisplay(t *testing.T) {
	store := testStore(t)
	ctx, id := context.Background(), store.Session().ID
	image, err := media.New("shot.png", "image/png", "png", 16, 16, bytes.Repeat([]byte("compressed-original"), 4096))
	if err != nil {
		t.Fatal(err)
	}
	invocation := toolapi.Call{ID: "read", Name: "view_image", Arguments: json.RawMessage(`{"path":"shot.png"}`)}
	seedMessages(t, store, []modelapi.Message{
		{Role: "user", Content: "Inspect this image"},
		{Role: "assistant", Calls: []toolapi.Call{invocation}},
		{Role: "tool", ToolName: "view_image", ToolCallID: "read", Content: `{"Path":"shot.png","Width":16,"Height":16}`, Images: []media.Image{image}},
		{Role: "user", Content: "Also check the spacing"},
	})
	mark, err := store.MemoryWatermark(ctx, id, 0)
	if err != nil {
		t.Fatal(err)
	}
	for _, keep := range []int{0, 1, 8192} {
		boundary, err := store.CompactionBoundary(ctx, id, mark.Timeline, keep)
		if err != nil || boundary > 1 {
			t.Fatalf("unread image compacted: boundary=%d keep=%d err=%v", boundary, keep, err)
		}
	}
	restored, err := store.ContextMessages(ctx, id, 0, 16*1024*1024, true, nil)
	if err != nil || len(restored) != 4 || len(restored[2].Images) != 1 || !bytes.Equal(restored[2].Images[0].Data, image.Data) {
		t.Fatalf("snapshot lost: count=%d err=%v", len(restored), err)
	}
	timeline, _, err := store.Timeline(ctx, id, 0, 10)
	if err != nil || len(timeline) != 2 {
		t.Fatal("terminal history hydrates image binary", err)
	}
	for _, record := range timeline {
		if len(record.Message.Images) != 0 || len(record.Message.Calls) != 0 {
			t.Fatal("terminal projection hydrated hidden tool data")
		}
	}
	records, _, err := store.MemoryRecords(ctx, id, 0, mark.Timeline)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := json.Marshal(records)
	if bytes.Contains(body, []byte("Y29tcHJlc3NlZC")) {
		t.Fatal("image binary leaked to summary input")
	}
	// Once a completed generation follows the image, the old group may be compacted.
	if err := store.AppendMessage(ctx, id, modelapi.Message{Role: "assistant", Content: "Observed layout"}); err != nil {
		t.Fatal(err)
	}
	mark, err = store.MemoryWatermark(ctx, id, 0)
	if err != nil {
		t.Fatal(err)
	}
	boundary, err := store.CompactionBoundary(ctx, id, mark.Timeline, 0)
	if err != nil || boundary != mark.Timeline {
		t.Fatalf("consumed image remained pinned: %d %v", boundary, err)
	}
}

func TestImageTextContextSkipsPixelsAndTheirBudget(t *testing.T) {
	s := testStore(t)
	ctx, id := context.Background(), s.Session().ID
	picture, _ := media.New("shot.png", "image/png", "png", 32, 32, bytes.Repeat([]byte{42}, 1<<20))
	prompt := strings.Repeat("inspect the archived layout\n", 3000)
	if err := s.AppendMessage(ctx, id, modelapi.Message{Role: "user", Content: prompt, Images: []media.Image{picture}}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.ContextMessages(ctx, id, 0, len(prompt)-1, false, nil); err == nil {
		t.Fatal("omitting the image also removed the text budget")
	}
	if _, err := s.db.Exec("UPDATE payloads SET body=x'00' WHERE raw_bytes > ?", len(prompt)*2); err != nil {
		t.Fatal(err)
	}
	if _, err := s.ContextMessages(ctx, id, 0, 16<<20, true, nil); err == nil {
		t.Fatal("fixture did not make the original image unavailable")
	}
	got, err := s.ContextMessages(ctx, id, 0, len(prompt)+8192, false, nil)
	if err != nil || len(got) != 1 || len(got[0].Images) != 0 || got[0].Content != prompt+modelapi.ImageOmissionNotice {
		t.Fatalf("text context restored omitted pixels or counted their size: %v", err)
	}
}
