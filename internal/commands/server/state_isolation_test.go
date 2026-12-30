// Purpose: Probe session attribution and failed draft storage accounting.
// Pattern: Application ownership regression tests.
// Usage: Run go test for this package; failures retain task and storage ownership.
// Related: internal/commands/server/state_page.go, internal/commands/server/draft_spool.go.
package server

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/keonho-kim/meca/internal/agent/record"
	"github.com/keonho-kim/meca/internal/agent/work"
	diagcatalog "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	faults "github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/runtime/receipt"
)

func twoSessions(t *testing.T) (*Service, *Conversation, *Conversation) {
	t.Helper()
	s := detailFixture(&detailHistory{}, nil)
	t.Cleanup(func() {
		if err := s.Close(); err != nil {
			t.Error(err)
		}
	})
	background := &Conversation{History: &detailHistory{}, Close: func() error { return nil }}
	background.Runtime.Session.ID = "session_BBBBBBBBBBBBBBBBBBBBBBBBBB"
	s.conversations.jobs = map[string]*Conversation{background.Runtime.Session.ID: background}
	return s, s.conversations.conversation, background
}

func TestMismatchedSessionTaskState(t *testing.T) {
	s, selected, background := twoSessions(t)
	s.requests.register(&request{task: receipt.Task{ID: "task_b", Session: background.Runtime.Session.ID, Status: "running"}, conversation: background})
	state, err := s.StatePage(t.Context(), selected.Runtime.Session.ID, "task_b", "", 32)
	if faults.Code(err) != diagcatalog.InvalidArgument {
		t.Fatalf("mismatched session and task accepted: %+v, %v", state, err)
	}
}

func TestRejoinedAgentRejectsOldDraftGeneration(t *testing.T) {
	s, r := projectionFixture()
	r.originals = map[string]*draftOriginal{}
	t.Cleanup(func() { cleanupDraftFixture(t, r) })
	s.emit(r, record.Event{Kind: "generation_started", Agent: "Hana", RunID: "old"})
	s.emit(r, record.Event{Kind: "stream", Agent: "Hana", RunID: "old", Text: strings.Repeat("old", 100)})
	previous := r.drafts["Hana"].Generation
	s.emit(r, record.Event{Kind: "team_notice", Agent: "Hana", Text: record.TeamComplete})
	s.emit(r, record.Event{Kind: "generation_started", Agent: "Hana", RunID: "new"})
	s.emit(r, record.Event{Kind: "stream", Agent: "Hana", RunID: "new", Text: strings.Repeat("new", 100)})
	page, err := s.ReadDraft(t.Context(), r.task.ID, "Hana", previous, 3, 16, false)
	if faults.Code(err) != diagcatalog.Conflict {
		t.Fatalf("old generation %d accepted: %q %v", previous, page.Text, err)
	}
}

func TestTargetedSettingEventSession(t *testing.T) {
	s, _, background := twoSessions(t)
	cursor := s.State().Cursor
	background.Mode = work.Team
	enabled := false
	if _, err := s.Configure(t.Context(), background.Runtime.Session.ID, ExecutionSettings{Team: &enabled}); err != nil {
		t.Fatal(err)
	}
	batch, err := s.Replay(cursor)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, event := range batch.Events {
		if event.Record.Kind == "settings_changed" {
			found = true
			if event.Session != background.Runtime.Session.ID {
				t.Fatalf("setting for %s broadcast as %s", background.Runtime.Session.ID, event.Session)
			}
		}
	}
	if !found {
		t.Fatal("no settings event for the background session")
	}
}

func TestFailedDraftSpoolReturnsCapacity(t *testing.T) {
	t.Setenv("TMPDIR", filepath.Join(t.TempDir(), "absent"))
	draftDisk.Lock()
	before := draftDisk.used
	draftDisk.Unlock()
	var draft draftText
	defer draft.close()
	draft.append(strings.Repeat("x", maxDraftBytes+1))
	if draft.failure == nil {
		t.Fatal("expected temporary storage failure")
	}
	draftDisk.Lock()
	after := draftDisk.used
	draftDisk.Unlock()
	if after != before {
		t.Fatalf("failed spool without a file retained %d reserved bytes", after-before)
	}
}
