// Purpose: Deliver reference invalidation to retained conversations while keeping their message bodies scoped.
// Pattern: Public stream filtering contract regression.
// Usage: go test ./internal/serverapi -run TestReferenceChangesRemainGlobal.
// Related: internal/serverapi/watch_scope.go, webui/src/pages/workspace/api/event-cache.ts.
package serverapi

import (
	"slices"
	"testing"

	"github.com/keonho-kim/meca/internal/agent/record"
	"github.com/keonho-kim/meca/internal/commands/server"
	v1 "github.com/keonho-kim/meca/internal/serverapi/gen/mecav1"
)

func TestReferenceChangesRemainGlobal(t *testing.T) {
	scope := bodyScope{workspace: "selected", session: "one", scoped: true, sessionOnly: true}
	batch := server.Batch{Events: []server.Event{
		{Cursor: "1", Workspace: "selected", Session: "two", Record: record.Event{Kind: "assistant_delta", Text: "private body"}},
		{Cursor: "2", Workspace: "other", Session: "two", MutationKey: "reference-change", Record: record.Event{Kind: "file_references_changed"}},
		{Cursor: "3", Workspace: "selected", Session: "one", Record: record.Event{Kind: "assistant_delta", Text: "selected body"}},
		{Cursor: "4", Workspace: "other", Session: "one", Record: record.Event{Kind: "assistant_delta", Text: "other body"}},
	}}
	api := &API{}
	for _, tc := range []struct {
		scope bodyScope
		want  []string
	}{
		{scope, []string{"2", "3"}},
		{bodyScope{}, []string{"1", "2", "3", "4"}},
	} {
		var got []string
		err := api.sendBatch(t.Context(), batch, tc.scope, "", func(n *v1.Notification) error {
			got = append(got, notificationCursor(n))
			if n.GetEvent().Cursor == "2" && n.GetEvent().MutationKey != "reference-change" {
				t.Error("reference invalidation lost its mutation key")
			}
			return nil
		})
		if err != nil || !slices.Equal(got, tc.want) {
			t.Fatalf("delivered cursors %v, want %v: %v", got, tc.want, err)
		}
	}
}
