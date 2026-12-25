// Purpose: Verify payload identity, encoding and exact restoration.
// Pattern: Feature-level behavior tests.
// Usage: go test ./internal/storage/sqlite.
// Related: internal/storage/sqlite/events.go, internal/storage/sqlite/messages.go, internal/storage/sqlite/export.go.
package sqlite

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"github.com/keonho-kim/meca/internal/agent/board"
	"github.com/keonho-kim/meca/internal/agent/work"
	"io"
	"math/rand"
	"strings"
	"testing"

	modelapi "github.com/keonho-kim/meca/internal/agent/model"
	runrecord "github.com/keonho-kim/meca/internal/agent/record"
	toolapi "github.com/keonho-kim/meca/internal/agent/tool"
)

func TestPayloadDeduplicatedAndRestored(t *testing.T) {
	s, err := newTestStore(t)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	ctx, id := context.Background(), s.Session().ID
	text := strings.Repeat("long shared reasoning\n", 10000)
	for range 3 {
		if err := s.RecordEvent(ctx, id, runrecord.Event{Kind: "thinking", Thinking: text}); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.AppendMessage(ctx, id, modelapi.Message{Role: "assistant", Content: "answer", Reasoning: text}); err != nil {
		t.Fatal(err)
	}
	var count int
	if err := s.db.QueryRow("SELECT COUNT(*) FROM payloads").Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatalf("expected a shared payload, got %d", count)
	}
	page, _, err := s.Timeline(ctx, id, 0, 10)
	if err != nil || len(page) != 4 || page[0].Event.Thinking != text || page[3].Message.Content != "answer" || page[3].Message.Reasoning != "" {
		t.Fatal("round trip failed", err)
	}
	messages, err := s.ContextMessages(ctx, id, 0, 1<<20, true, nil)
	if err != nil || len(messages) != 1 || messages[0].Reasoning != text {
		t.Fatal("model history lost full reasoning", err)
	}
	var output bytes.Buffer
	if err := s.Export(ctx, id, &output); err != nil {
		t.Fatal(err)
	}
	decoder := json.NewDecoder(&output)
	for range 4 {
		var record struct{ Body json.RawMessage }
		if err := decoder.Decode(&record); err != nil {
			t.Fatal(err)
		}
		if !bytes.Contains(record.Body, []byte("long shared reasoning")) {
			t.Fatal("export omitted payload")
		}
	}
}

func TestPayloadKeepsNativeArgumentBytes(t *testing.T) {
	s, err := newTestStore(t)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	ctx, id := context.Background(), s.Session().ID
	args := json.RawMessage(fmt.Sprintf(`{"path":"a.go","content":%q}`, strings.Repeat("source", 10000)))
	call := toolapi.Call{ID: "call_payload", Name: "write_file", Arguments: args}
	if err := s.AppendMessage(ctx, id, modelapi.Message{Role: "assistant", Calls: []toolapi.Call{call}}); err != nil {
		t.Fatal(err)
	}
	if err := s.RecordEvent(ctx, id, runrecord.Event{Kind: "tool_succeeded", Call: &call, CallID: call.ID}); err != nil {
		t.Fatal(err)
	}
	page, _, err := s.Timeline(ctx, id, 0, 10)
	if err != nil || len(page) != 1 || page[0].Event.Call == nil || bytes.Contains(page[0].Event.Call.Arguments, []byte("source")) {
		t.Fatal("display loaded hidden source arguments", err)
	}
	messages, err := s.ContextMessages(ctx, id, 0, 1<<20, true, nil)
	if err != nil || len(messages) != 1 || !bytes.Equal(messages[0].Calls[0].Arguments, args) {
		t.Fatal("canonical native argument bytes changed", err)
	}
	var exported bytes.Buffer
	if err = s.Export(ctx, id, &exported); err != nil || !bytes.Contains(exported.Bytes(), []byte("sourcesource")) {
		t.Fatal("export lost native argument content", err)
	}
	if _, err := s.db.Exec("UPDATE payloads SET body=x'00'"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.ContextMessages(ctx, id, 0, 1024*1024, true, nil); err == nil {
		t.Fatal("corrupt payload accepted")
	}
}

func TestToolPayloadSharesOneOriginal(t *testing.T) {
	store, err := newTestStore(t)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	input := make([]byte, 64<<10)
	if _, err := rand.New(rand.NewSource(1)).Read(input); err != nil {
		t.Fatal(err)
	}
	output, err := json.Marshal(map[string]string{"body": base64.StdEncoding.EncodeToString(input)})
	if err != nil {
		t.Fatal(err)
	}
	call := toolapi.Call{ID: "call_one", Name: "load_skill", Arguments: json.RawMessage(`{"id":"project:review"}`)}
	message := modelapi.Message{Role: "tool", ToolName: call.Name, ToolCallID: call.ID, Content: string(output)}
	event := runrecord.Event{Kind: "tool_succeeded", CallID: call.ID, Call: &call, Output: output}
	if err := store.Commit(t.Context(), store.Session().ID, []runrecord.Entry{{Message: &message}, {Event: &event}}); err != nil {
		t.Fatal(err)
	}
	var count int
	if err := store.db.QueryRowContext(t.Context(), "SELECT COUNT(*) FROM payloads").Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatalf("same semantic tool output stored in %d distinct payload representations", count)
	}
}

func TestPayloadRestoredAfterReopen(t *testing.T) {
	s, err := newTestStore(t)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	text := strings.Repeat("payload line\n", 10000)
	if err := s.RecordEvent(context.Background(), s.Session().ID, runrecord.Event{Kind: "thinking", Thinking: text}); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	db, err := connect(context.Background(), s.path, false)
	if err != nil {
		t.Fatal(err)
	}
	reopened := &Store{db: db, path: s.path, session: s.session}
	t.Cleanup(func() { reopened.Close() })
	page, _, err := reopened.Timeline(context.Background(), s.Session().ID, 0, 10)
	if err != nil || len(page) != 1 || page[0].Event.Thinking != text {
		t.Fatal("stored payload not restored after reopening", err)
	}
}

func TestCapturedOutputIsDurableAndExcludedFromProjections(t *testing.T) {
	store, err := newTestStore(t)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	ctx := context.Background()
	id := store.Session().ID
	capture, _ := json.Marshal(map[string]string{"Stdout": strings.Repeat("full-captured-output 한글🙂\n", 10000)})
	blocks, err := store.PrepareCapture(ctx, func(out io.Writer) error {
		_, err := io.Copy(out, bytes.NewReader(capture))
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if blocks == nil {
		t.Fatal("missing capture")
	}
	defer blocks.Close()
	if err = store.RecordEvent(ctx, id, runrecord.Event{Kind: "tool_succeeded", PreparedCapture: blocks, Output: json.RawMessage(`{"Stdout":"excerpt"}`)}); err != nil {
		t.Fatal(err)
	}
	page, _, err := store.Timeline(ctx, id, 0, 10)
	if err != nil || len(page) != 1 || len(page[0].Event.Capture) != 0 {
		t.Fatalf("capture leaked into terminal projection: %v", err)
	}
	var exported bytes.Buffer
	if err = store.Export(ctx, id, &exported); err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(exported.Bytes(), capture) {
		t.Fatal("original capture was not retained")
	}
}

func TestSwarmReportSurvivesChildClose(t *testing.T) {
	root, err := newTestStore(t)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	ctx := t.Context()
	child, lease, _, err := root.OpenSwarmChild(ctx, work.Task{Mode: "single"})
	if err != nil {
		t.Fatal(err)
	}
	defer lease.Close()
	text := strings.Repeat("01234한글 \"🙂\"\n", 70000)
	var ref runrecord.MessageReference
	if err := child.Commit(ctx, child.Session().ID, []runrecord.Entry{{Message: &modelapi.Message{Role: "assistant", Content: text}, MessageReceipt: &ref}}); err != nil {
		child.Close()
		t.Fatal(err)
	}
	if err := child.AppendMessage(ctx, child.Session().ID, modelapi.Message{Role: "assistant", Content: "later reply"}); err != nil {
		child.Close()
		t.Fatal(err)
	}
	if err := child.Close(); err != nil {
		t.Fatal(err)
	}
	if ref.Sequence == 0 {
		t.Fatal("missing stored report")
	}
	var got strings.Builder
	if err := root.StreamSwarmReport(ctx, ref, &got); err != nil || got.String() != text {
		t.Fatal("handoff lost report", err)
	}
}

func TestMixedHistoryRestoresLargeOriginals(t *testing.T) {
	s, err := newTestStore(t)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	ctx, id := t.Context(), s.Session().ID
	data := make([]byte, 2<<20)
	if _, err := rand.New(rand.NewSource(9)).Read(data); err != nil {
		t.Fatal(err)
	}
	m := modelapi.Message{Role: "assistant", Content: base64.StdEncoding.EncodeToString(data), Reasoning: strings.Repeat("한글 <&> 🙂\n", 90000)}
	if err = s.AppendMessage(ctx, id, m); err != nil {
		t.Fatal(err)
	}
	ms, err := s.ContextMessages(ctx, id, 0, 10<<20, true, nil)
	if err != nil || len(ms) != 1 || ms[0].Content != m.Content || ms[0].Reasoning != m.Reasoning {
		t.Fatal("mixed text changed after commit", err)
	}
}

// Resume between the child commit and the parent acknowledgement.
func TestResumePublishesOnlyCommittedEvidence(t *testing.T) {
	root, err := newTestStore(t)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	ctx := t.Context()
	child, lease, _, err := root.OpenSwarmChild(ctx, work.Task{Mode: "single"})
	if err != nil {
		t.Fatal(err)
	}
	id := child.Session().ID
	p := board.Post{Actor: board.Actor{Session: id, Branch: id, Space: "Swarm", Name: "Ren"}, Key: "one", Tool: "report", Title: "result"}
	entries := []runrecord.Entry{{Message: &modelapi.Message{Role: "assistant", Content: "result"}, Board: &p}}
	if err = child.commit(ctx, id, entries, 0, nil); err != nil {
		t.Fatal(err)
	}
	if _, err = root.PublishPost(ctx, p); err != nil {
		t.Fatal(err)
	}
	p.Key = "two"
	if err = child.commit(ctx, id, entries, 0, nil); err != nil {
		t.Fatal(err)
	}
	child.Close()
	lease.Close()
	resumed, l, _, err := root.OpenSwarmChild(ctx, work.Task{Session: id, Mode: "single"})
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	defer resumed.Close()
	page, err := root.BoardPage(ctx, board.Actor{Space: "Swarm"}, board.Query{}, 0)
	if err != nil || len(page.Items) != 2 {
		t.Fatal(page, err)
	}
}
