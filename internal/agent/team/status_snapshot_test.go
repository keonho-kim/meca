// Purpose: Keep passive command observations bounded while preserving their public originals and important facts.
// Pattern: Room projection and admission regression tests.
// Usage: Team tests cover repeated commands and failures.
// Related: internal/agent/team/command_status.go, internal/agent/team/inbox.go, internal/agent/team/membership.go.
package team

import (
	"fmt"
	"strings"
	"testing"

	runrecord "github.com/keonho-kim/meca/internal/agent/record"
	toolapi "github.com/keonho-kim/meca/internal/agent/tool"
	faults "github.com/keonho-kim/meca/internal/diagnostics/fault"
)

func TestPassiveStatusReplacesTransientViewWithoutGrowingPrivateHistory(t *testing.T) {
	r := testRoom(t)
	a, b := &Peer{ID: "Hana", room: r}, &Peer{ID: "Ren", room: r}
	for i := range 2 {
		command := fmt.Sprintf("cat file-%d.txt", i)
		op := &toolapi.Operation{Name: "execute_command", Status: "tool_succeeded", Command: command,
			Process: &toolapi.ProcessOutcome{CommandID: fmt.Sprint(i), Status: "exited"}}
		if err := a.Emit(runrecord.Event{Kind: "tool_succeeded", Operation: op}); err != nil {
			t.Fatal(err)
		}
		batch, err := b.Inbox(r.ctx)
		if err != nil || len(batch.Messages) != 0 || batch.Cursor == 0 {
			t.Fatal("passive status entered permanent peer history", batch, err)
		}
	}
	text := b.ContextObservations(nil).Text
	if !strings.Contains(text, "file-1.txt") || strings.Contains(text, "file-0.txt") {
		t.Fatal("transient command state accumulated old commands", text)
	}
	values, _, err := b.ReadMessages(r.ctx, 0)
	if err != nil || len(values) != 2 {
		t.Fatal("original public history was discarded", len(values), err)
	}
	op := &toolapi.Operation{Name: "execute_command", Status: "tool_failed", Failure: &faults.Failure{Code: "command_failed", Detail: "check failed"},
		Process: &toolapi.ProcessOutcome{CommandID: "failure", Status: "exited", ExitCode: 1}}
	if err := a.Emit(runrecord.Event{Kind: "tool_failed", Operation: op}); err != nil {
		t.Fatal(err)
	}
	batch, err := b.Inbox(r.ctx)
	if err != nil || len(batch.Messages) != 1 || !strings.Contains(batch.Messages[0].Content, "check failed") || strings.Contains(b.ContextObservations(nil).Text, "file-1.txt") {
		t.Fatal("failure was hidden by a stale successful status", batch, err)
	}
}
