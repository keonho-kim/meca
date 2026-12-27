// Purpose: Keep public context complete while removing duplicate repeated declarations and opinions.
// Pattern: Model-input projection regression tests.
// Usage: Team tests supply uncompacted history directly without invoking a provider.
// Related: internal/agent/team/context_projection.go, internal/agent/team/work_context.go.
package team

import (
	"context"
	"strings"
	"testing"

	projection "github.com/keonho-kim/meca/internal/agent/context"
	model "github.com/keonho-kim/meca/internal/agent/model"
	"github.com/keonho-kim/meca/internal/agent/record"
	"github.com/keonho-kim/meca/internal/agent/team/source"
	"github.com/keonho-kim/meca/internal/agent/tool"
)

func TestContextProjectionRestoresDetailsOnlyWhenHistoryLacksThem(t *testing.T) {
	r := testRoom(t)
	a, b := &Peer{ID: "Hana", room: r}, &Peer{ID: "Ren", room: r}
	r.active[a.ID].invited = source.WorkDomain{Domain: "initial-domain"}
	plan := WorkPlan{Domains: []source.WorkDomain{{Domain: "auth-api"}}}
	work, err := a.SetWork("Authentication", []string{"/project/auth"}, "Locked accounts return 423", 0, plan)
	if err != nil {
		t.Fatal(err)
	}
	_, err = a.Discuss(r.ctx, "Preserve existing client behavior", work.Sequence, nil)
	if err != nil {
		t.Fatal(err)
	}
	batch, err := b.Inbox(r.ctx)
	if err != nil {
		t.Fatal(err)
	}
	b.BeginDecision()
	text := b.ContextObservations(batch.Messages).Text
	if len(batch.Messages) == 0 || !strings.Contains(batch.Messages[0].Content, "auth-api") ||
		strings.Contains(text, "auth-api") || strings.Contains(text, "initial-domain") {
		t.Fatal("domain ownership missing, stale or repeated", text)
	}
	if strings.Contains(text, "Locked accounts return 423") || strings.Contains(text, "Preserve existing client behavior") || !strings.Contains(text, a.ID) {
		t.Fatal("duplicate bodies in repeated context", text)
	}
	afterCompaction := b.ContextObservations(nil).Text
	if !strings.Contains(afterCompaction, "auth-api") || strings.Contains(afterCompaction, "initial-domain") {
		t.Fatal("compaction lost the effective domain", afterCompaction)
	}
	if !strings.Contains(afterCompaction, "Locked accounts return 423") || strings.Contains(afterCompaction, "Preserve existing client behavior") || !strings.Contains(afterCompaction, "unread") {
		t.Fatal("compaction lost current collaboration details", afterCompaction)
	}
	ownHistory := []model.Message{
		{Role: "assistant", Calls: []tool.Call{{ID: "work", Name: "codemode"}}},
		{Role: "tool", ToolCallID: "work", ToolName: "codemode", Source: &source.Public{Author: a.ID, Kind: "team_work", Sequence: work.Sequence}},
	}
	if _, err = a.Inbox(r.ctx); err != nil {
		t.Fatal(err)
	}
	a.BeginDecision()
	if text = a.ContextObservations(ownHistory).Text; strings.Contains(text, "Locked accounts return 423") || strings.Contains(text, "Preserve existing client behavior") {
		t.Fatal("own native results repeated their source bodies", text)
	}
}

func TestTeamActivityReusesOnlyPinnedScope(t *testing.T) {
	r := testRoom(t)
	p := &Peer{ID: "Hana", room: r}
	if _, err := p.SetWork("Inspect component", []string{"/project/component"}, "Review contract", 0); err != nil {
		t.Fatal(err)
	}
	other := &Peer{ID: "Ren", room: r}
	version := 0
	in := projection.Input{TeamUpdates: true, Projection: &projection.Projection{}, MaxBytes: 8192,
		RedactionVersion: func() int { return version },
		Redact:           func(s string) string { return strings.ReplaceAll(s, "private-status", "[masked]") }}
	next := func(command string) string {
		t.Helper()
		if command != "" {
			op := &tool.Operation{Name: "execute_command", Command: command, Status: "tool_succeeded", Process: &tool.ProcessOutcome{CommandID: command, Status: "exited"}}
			if err := other.Emit(record.Event{Kind: "tool_succeeded", Operation: op}); err != nil {
				t.Fatal(err)
			}
		}
		in.Observations = p.ContextObservations(nil)
		in.Messages = append(in.Messages, model.Message{Role: "assistant", Content: "working"})
		if in.MaxBytes == 0 {
			// Only the current snapshot and actual conversation fit.
			in.MaxBytes = len(in.Observations.Text)
			for _, m := range in.Messages {
				in.MaxBytes += m.ContextBytes()
			}
		}
		result, err := projection.Build(in)
		if err != nil {
			t.Fatal(err)
		}
		return result.Messages[len(result.Messages)-1].Content
	}
	if got := next("build-api"); !strings.Contains(got, "Inspect component") || !strings.Contains(got, "build-api") {
		t.Fatal("missing scope", got)
	}
	_, resume, err := other.Wait(0, p.ID, "", "")
	if err != nil || resume == nil {
		t.Fatal("dependency unavailable", err)
	}
	if got := next(""); strings.Contains(got, "Inspect component") || !strings.Contains(got, "waiting") {
		t.Fatal("waiting should change only current activity", got)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	_, _ = resume(ctx)
	if got := next("verify-api"); strings.Contains(got, "Inspect component") || !strings.Contains(got, "verify-api") || strings.Contains(got, "waiting") {
		t.Fatal("lost activity or repeated scope", got)
	}
	in.MaxBytes = 0
	if got := next("merged"); !strings.Contains(got, "Inspect component") || !strings.Contains(got, "merged") {
		t.Fatal("evicted scope not restored", got)
	}
	in.MaxBytes = 8192
	if got := next("private-status"); strings.Contains(got, "private-status") || !strings.Contains(got, "[masked]") {
		t.Fatal("unmasked activity", got)
	}
	version++
	if got := next("done"); !strings.Contains(got, "Inspect component") || strings.Contains(got, "private-status") {
		t.Fatal("reused a stale snapshot after credential change", got)
	}
}
