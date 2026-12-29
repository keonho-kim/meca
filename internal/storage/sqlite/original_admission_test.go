// Purpose: Verify read admission for original tool details and metadata.
// Pattern: Feature-level behavior tests.
// Usage: go test ./internal/storage/sqlite.
// Related: internal/storage/sqlite/read_budget.go, internal/storage/sqlite/timeline.go, internal/storage/sqlite/tool_detail.go.
package sqlite

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/keonho-kim/meca/internal/agent/model"
	"github.com/keonho-kim/meca/internal/agent/record"
	"github.com/keonho-kim/meca/internal/agent/tool"
	"github.com/keonho-kim/meca/internal/storage/history"
)

func TestOriginalReadAdmissionPrecedesDecoding(t *testing.T) {
	s := testStore(t)
	id := s.Session().ID
	if err := s.AppendMessage(t.Context(), id, model.Message{Role: "assistant", Content: strings.Repeat("x", 1<<20)}); err != nil {
		t.Fatal(err)
	}

	if _, err := s.db.Exec("UPDATE payloads SET body=x'00'"); err != nil {
		t.Fatal(err)
	}
	refused := errors.New("original reservation refused")
	reserve := func(bytes int) error {
		if bytes > 64<<10 {
			return refused
		}
		return nil
	}
	if _, _, err := s.TimelineSummaries(t.Context(), id, 0, 1, history.ReadBounds{MaxBytes: 2 << 20, Reserve: reserve}); !errors.Is(err, refused) {
		t.Fatal("detail payload was decoded before admission", err)
	}
}

func TestToolDetailBudgetIncludesMetadata(t *testing.T) {
	store := testStore(t)
	arguments, err := json.Marshal(map[string]string{"command": strings.Repeat("x", 128<<10)})
	if err != nil {
		t.Fatal(err)
	}
	event := record.Event{Kind: "tool_succeeded", CallID: "large", Call: &tool.Call{ID: "large", Name: "execute_command", Arguments: arguments}, Output: []byte(`{"Status":"exited","ExitCode":0}`)}
	if err := store.RecordEvent(t.Context(), store.Session().ID, event); err != nil {
		t.Fatal(err)
	}
	_, err = store.ToolEvent(t.Context(), record.EventReference{Session: store.Session().ID, Sequence: 1}, history.ReadBounds{MaxBytes: 64 << 10})
	if !errors.Is(err, history.ErrReadLimit) {
		t.Fatal("large public arguments escaped original-read admission", err)
	}
}
