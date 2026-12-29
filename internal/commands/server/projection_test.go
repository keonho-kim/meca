// Purpose: Verify replay bounds, retry resets and immutable projections independently of I/O.
// Pattern: Deterministic event contract tests.
// Usage: go test ./internal/commands/server.
// Related: internal/commands/server/projection.go, internal/commands/server/events.go.
package server

import (
	"context"
	"strings"
	"testing"

	"github.com/keonho-kim/meca/internal/agent/record"
	"github.com/keonho-kim/meca/internal/agent/tool"
	"github.com/keonho-kim/meca/internal/config"
	"github.com/keonho-kim/meca/internal/runtime/receipt"
)

func projectionFixture() (*Service, *request) {
	s := &Service{ctx: context.Background(), options: Options{Config: config.Defaults()}, feed: newEventLog()}
	r := &request{task: receipt.Task{ID: "task-test"}, drafts: map[string]*draftState{}}
	s.requests.register(r)
	return s, r
}

func cleanupDraftFixture(t testing.TB, r *request) {
	t.Helper()
	for _, draft := range r.drafts {
		draft.clearPreviews()
	}
	if err := r.closeDrafts(); err != nil {
		t.Error(err)
	}
}

func TestReplayBoundsAndExpiredCursorSnapshot(t *testing.T) {
	s, r := projectionFixture()
	old := s.State().Cursor
	text := strings.Repeat("a", maxTextBytes)
	for i := 0; i < maxEvents*2; i++ {
		s.emit(r, record.Event{Kind: "progress", Text: text})
	}
	if len(s.feed.entries) > maxEvents || s.feed.bytes > maxEventBytes {
		t.Fatal(len(s.feed.entries), s.feed.bytes)
	}
	batch, err := s.Next(t.Context(), old)
	if err != nil || batch.Snapshot == nil || batch.Snapshot.Task.ID != "task-test" {
		t.Fatal(batch, err)
	}
	if _, err := s.Next(t.Context(), "invalid"); err == nil {
		t.Fatal("malformed cursor accepted")
	}
	current := s.State().Cursor
	s.feed = newEventLog()
	batch, err = s.Next(t.Context(), current)
	if err != nil || batch.Snapshot == nil {
		t.Fatal(batch, err)
	}
	for i := 0; i < maxEvents*2; i++ {
		s.emit(r, record.Event{Kind: "progress"})
	}
	if len(s.feed.entries) != maxEvents {
		t.Fatal("count bound was not enforced", len(s.feed.entries))
	}
}

func TestDeltaRetryAndBorrowedToolBuffers(t *testing.T) {
	s, r := projectionFixture()
	t.Cleanup(func() { cleanupDraftFixture(t, r) })
	cursor := s.State().Cursor
	s.emit(r, record.Event{Kind: "generation_started", Agent: "Hana"})
	s.emit(r, record.Event{Kind: "stream", Agent: "Hana", Text: "hello", Thinking: "plan"})
	s.emit(r, record.Event{Kind: "stream", Agent: "Hana", Text: "hello world", Thinking: "plan"})
	s.emit(r, record.Event{Kind: "generation_started", Agent: "Hana"})
	s.emit(r, record.Event{Kind: "stream", Agent: "Hana", Text: "replacement"})
	call := tool.Call{ExecutionID: "inner", ParentExecutionID: "code", BatchID: "parallel", ID: "c", Name: "write_file", Arguments: []byte(`{"path":"a"}`)}
	s.emit(r, record.Event{Kind: "tool_succeeded", Call: &call, Output: []byte(`{"large":"original"}`), Reference: &record.EventReference{Session: "session-test", Sequence: 7}})
	call.Arguments[0] = '!'
	batch, err := s.Next(t.Context(), cursor)
	if err != nil {
		t.Fatal(err)
	}
	if len(batch.Events) != 6 {
		t.Fatal(len(batch.Events))
	}
	if !batch.Events[0].Reset || batch.Events[1].Record.Text != "hello" || batch.Events[2].Record.Text != " world" || !batch.Events[3].Reset || batch.Events[4].Generation != 2 {
		t.Fatal(batch.Events)
	}
	last := batch.Events[5]
	if last.Record.Call.ParentExecutionID != "code" || last.Record.Call.ExecutionID != "inner" || last.Record.Call.BatchID != "parallel" || !last.Truncated || len(last.Record.Output) != 0 || last.Record.Reference.Sequence != 7 || last.Record.Call.Arguments[0] != '{' {
		t.Fatal(last)
	}
}

func TestLargeDraftDoesNotRetainFullSnapshots(t *testing.T) {
	s, r := projectionFixture()
	t.Cleanup(func() { cleanupDraftFixture(t, r) })
	text := strings.Repeat("界", 100000)
	s.emit(r, record.Event{Kind: "generation_started"})
	s.emit(r, record.Event{Kind: "stream", Text: text, Thinking: text})
	state := s.State()
	if len(state.Drafts) != 1 || !state.Drafts[0].Truncated || len(state.Drafts[0].Text) > draftPreviewBytes || s.feed.bytes > maxEventBytes {
		t.Fatal(state.Drafts, s.feed.bytes)
	}
}

func TestReplayByteBudgetIncludesCompletionErrors(t *testing.T) {
	s, _ := projectionFixture()
	for range maxEvents {
		s.publish(Event{Status: "interrupted", Error: strings.Repeat("e", 4096), Record: record.Event{Kind: "request_finished"}})
	}
	retained := 0
	for _, entry := range s.feed.entries {
		e := entry.value
		retained += len(e.Error) + len(e.Status) + len(e.Cursor) + len(e.Task) + len(e.Record.Kind)
	}
	if retained > maxEventBytes {
		t.Fatalf("retained strings exceed byte budget: %d > %d", retained, maxEventBytes)
	}
}
