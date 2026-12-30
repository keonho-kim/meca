// Purpose: Verify authorized original reads preserve full content and stream large fields with bounded scratch.
// Pattern: Real SQLite and native detail-lease integration test.
// Usage: go test ./internal/serverapi -run TestLargeOriginal.
// Related: internal/commands/server/detail.go, internal/storage/sqlite/timeline.go.
package serverapi

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/keonho-kim/meca/internal/agent/model"
	"github.com/keonho-kim/meca/internal/agent/record"
	"github.com/keonho-kim/meca/internal/commands/server"
	"github.com/keonho-kim/meca/internal/serverapi/detail"
	"github.com/keonho-kim/meca/internal/storage/history"
)

func TestLargeOriginalSurvivesSmallerPreviewBudget(t *testing.T) {
	f := newFixture(t, idleGenerator)
	state, err := f.app.Select(t.Context(), "", true)
	if err != nil {
		t.Fatal(err)
	}
	text := strings.Repeat("x", server.MaxReadBytes+1024)
	if err := f.store.AppendMessage(t.Context(), state.Session.ID, model.Message{Role: "assistant", Content: text}); err != nil {
		t.Fatal(err)
	}
	preview, _, err := f.app.History(t.Context(), state.Session.ID, 0, 1)
	if err != nil || len(preview) != 1 || !preview[0].Truncated || len(preview[0].Message.Content) != 16<<10 {
		t.Fatal("bounded preview could not read a large original", err)
	}
	read, err := f.app.OpenDetail(t.Context(), server.DetailSource{Session: state.Session.ID, HistorySequence: 1})
	if err != nil {
		t.Fatal(err)
	}
	defer read.Release()
	value, err := read.Load(nil)
	if err != nil || value.History == nil || value.History.Message.Content != text {
		t.Fatal("original detail was lost", err)
	}
}

func TestLargeOriginalFieldsStreamThroughAuthorizedReadLease(t *testing.T) {
	f := newFixture(t, idleGenerator)
	state, err := f.app.Select(t.Context(), "", true)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.api.Remember("original-field-secret"); err != nil {
		t.Fatal(err)
	}
	output, err := json.Marshal(map[string]any{"stdout": "original-field-secret " + strings.Repeat("x", 4<<20), "exit_code": 0})
	if err != nil {
		t.Fatal(err)
	}
	if err := f.store.RecordEvent(t.Context(), state.Session.ID, record.Event{Kind: "tool_succeeded", Output: output}); err != nil {
		t.Fatal(err)
	}
	for _, list := range []bool{true, false} {
		source := server.DetailSource{Session: state.Session.ID, Tool: record.EventReference{Sequence: 1}, View: server.DetailToolResult, ListFields: list}
		if !list {
			source.Field = "stdout"
		}
		read, err := f.app.OpenDetail(t.Context(), source)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(read.Release)
		var opened, reserved int
		request := detail.Request{Session: read.Session, Source: read.Source, Version: f.api.RedactionVersion, NewMask: f.api.NewMask,
			OpenOriginal: func(reserve func(int) error) (original history.Original, supported bool, err error) {
				opened++
				return read.OpenOriginal(func(bytes int) error { reserved = max(reserved, bytes); return reserve(bytes) })
			}, Load: func(func(int) error) (server.DetailOriginal, error) {
				t.Fatal("indexed original fell back to complete typed hydration")
				return server.DetailOriginal{}, nil
			}}
		page, total, revision, err := f.api.Details.Read(t.Context(), request, 0, 1024)
		if err != nil || reserved >= 2<<20 || opened != 1 {
			t.Fatal("original was not admitted with bounded scratch", reserved, opened, err)
		}
		if list {
			if string(page) != `["exit_code","stdout"]` {
				t.Fatal("field list changed", string(page))
			}
		} else {
			if total <= 4<<20 || len(page) != 1024 || !strings.HasPrefix(string(page), "[redacted] ") {
				t.Fatal("selected field lost masking or paging", total, string(page[:min(32, len(page))]))
			}
			request.Expected = revision
			if _, _, _, err := f.api.Details.Read(t.Context(), request, 1024, 1024); err != nil || opened != 1 {
				t.Fatal("warm page reopened the original", opened, err)
			}
		}
		read.Release()
	}
}
