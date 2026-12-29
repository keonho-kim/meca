// Purpose: Preserve ordered original records and atomic groups in scripted runtime tests.
// Pattern: In-memory and SQLite journal fixtures with test-owned lifetimes.
// Usage: Runtime tests share this journal and its atomic message/event groups.
// Related: internal/agent/run/run_test.go, internal/agent/run/outcome_commit_test.go.
package run

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"

	modelapi "github.com/keonho-kim/meca/internal/agent/model"
	runrecord "github.com/keonho-kim/meca/internal/agent/record"
	"github.com/keonho-kim/meca/internal/storage/sqlite"
)

type journal struct {
	failKind string
	messages []modelapi.Message
	events   []runrecord.Event
}

func (j *journal) ContextMessages(_ context.Context, _ string, after int64, maxBytes int, _ bool, _ func(int) error) ([]modelapi.Message, error) {
	if after != 0 {
		return nil, fmt.Errorf("test journal does not support compaction")
	}
	bytes := 0
	for _, m := range j.messages {
		bytes += len(m.Content) + len(m.Calls)
	}
	if bytes > maxBytes {
		return nil, fmt.Errorf("conversation limit exceeded")
	}
	return append([]modelapi.Message(nil), j.messages...), nil
}
func (j *journal) AppendMessage(_ context.Context, _ string, m modelapi.Message) error {
	j.messages = append(j.messages, m)
	return nil
}
func (j *journal) RecordEvent(_ context.Context, _ string, e runrecord.Event) error {
	if j.failKind != "" && e.Kind == j.failKind {
		return fmt.Errorf("simulated journal failure")
	}
	body, err := json.Marshal(e)
	if err != nil {
		return err
	}
	var copy runrecord.Event
	if err = json.Unmarshal(body, &copy); err != nil {
		return err
	}
	j.events = append(j.events, copy)
	return nil
}
func (j *journal) Commit(ctx context.Context, session string, records []runrecord.Entry) error {
	copy := &journal{failKind: j.failKind, messages: append([]modelapi.Message(nil), j.messages...), events: append([]runrecord.Event(nil), j.events...)}
	for _, r := range records {
		if r.Message != nil {
			if err := copy.AppendMessage(ctx, session, *r.Message); err != nil {
				return err
			}
		}
		if r.Event != nil {
			if err := copy.RecordEvent(ctx, session, *r.Event); err != nil {
				return err
			}
		}
	}
	j.messages, j.events = copy.messages, copy.events
	return nil
}

// persistedJournal exercises the same committed records used by history, recovery and compaction.
func persistedJournal(t *testing.T, project string) *sqlite.Store {
	t.Helper()
	sessions, err := sqlite.OpenSessions(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	db, err := sessions.Create(t.Context(), project, project)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := db.Close(); err != nil {
			t.Error(err)
		}
	})
	return db
}
