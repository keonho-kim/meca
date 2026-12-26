// Purpose: Keep public context complete while removing duplicate repeated declarations and opinions.
// Pattern: Model-input projection regression tests.
// Usage: Team tests supply uncompacted history directly without invoking a provider.
// Related: internal/agent/team/context_projection.go, internal/agent/team/work_context.go.
package team

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	projection "github.com/keonho-kim/meca/internal/agent/context"
	model "github.com/keonho-kim/meca/internal/agent/model"
	"github.com/keonho-kim/meca/internal/agent/team/source"
	"github.com/keonho-kim/meca/internal/agent/tool"
)

func TestContextProjectionRestoresDetailsOnlyWhenHistoryLacksThem(t *testing.T) {
	r := testRoom(t)
	a, b := &Peer{ID: "Hana", room: r}, &Peer{ID: "Ren", room: r}
	work, err := a.SetWork("Authentication", []string{"/project/auth"}, "Locked accounts return 423", 0)
	if err != nil {
		t.Fatal(err)
	}
	seq, err := a.Discuss(r.ctx, "Preserve existing client behavior", work.Sequence, nil)
	if err != nil {
		t.Fatal(err)
	}
	batch, err := b.Inbox(r.ctx)
	if err != nil {
		t.Fatal(err)
	}
	b.BeginDecision()
	text := b.ContextObservations(batch.Messages).Text
	if strings.Contains(text, "Locked accounts return 423") || strings.Contains(text, "Preserve existing client behavior") || !strings.Contains(text, "current work #") {
		t.Fatal("duplicate bodies in repeated context", text)
	}
	if repeated := b.ContextObservations(batch.Messages).Text; repeated != text {
		t.Fatal("unchanged projection changed")
	}
	afterCompaction := b.ContextObservations(nil).Text
	if !strings.Contains(afterCompaction, "Locked accounts return 423") || !strings.Contains(afterCompaction, "Preserve existing client behavior") {
		t.Fatal("compaction lost current collaboration details", afterCompaction)
	}
	orphan := []model.Message{{Role: "tool", ToolName: "set_work", ToolCallID: "missing", Content: "{\"sequence\":1}"}}
	if text = b.ContextObservations(orphan).Text; !strings.Contains(text, "Locked accounts return 423") {
		t.Fatal("an orphan result hid a declaration absent from context")
	}
	ownHistory := []model.Message{}
	for _, value := range []struct {
		name string
		seq  int64
	}{{"set_work", work.Sequence}, {"discuss", seq}} {
		raw, _ := json.Marshal(map[string]int64{"sequence": value.seq})
		ownHistory = append(ownHistory, model.Message{Role: "assistant", Calls: []tool.Call{{ID: value.name, Name: value.name, Arguments: json.RawMessage("{}")}}})
		ownHistory = append(ownHistory, model.Message{Source: &source.Public{Author: a.ID, Kind: map[string]string{"set_work": "team_work", "discuss": "team_discussion"}[value.name], Sequence: value.seq}, Role: "tool", ToolCallID: value.name, ToolName: value.name, Content: string(raw)})
	}
	if _, err = a.Inbox(r.ctx); err != nil {
		t.Fatal(err)
	}
	a.BeginDecision()
	if text = a.ContextObservations(ownHistory).Text; strings.Contains(text, "Locked accounts return 423") || strings.Contains(text, "Preserve existing client behavior") {
		t.Fatal("own native results repeated their source bodies", text)
	}
}

func TestScopeBoundsRetainedTextAndComparesFullContent(t *testing.T) {
	r := testRoom(t)
	p := &Peer{ID: "Hana", room: r}
	summary, contract := strings.Repeat("s", 1<<20), strings.Repeat("c", 1<<20)
	first, err := p.SetWork(summary, []string{"/project/auth"}, contract, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(first.Summary) > 4096 || len(first.Contract) > 4096 {
		t.Fatal("state retained full input")
	}
	same, err := p.SetWork(summary, []string{"/project/auth"}, contract, 0)
	if err != nil || same.Sequence != first.Sequence {
		t.Fatal("unchanged full content produced a publication", err)
	}
	changed, err := p.SetWork(summary, []string{"/project/auth"}, contract+"different tail", 0)
	if err != nil || changed.Revision != first.Revision+1 {
		t.Fatal("equal previews hid a full-content change", err)
	}
	notes, _, err := p.ReadMessages(r.ctx, 0)
	if err != nil || notes[len(notes)-1].Note.Work.Contract != contract+"different tail" {
		t.Fatal("full source was truncated", err)
	}
}

func TestTeamActivityReusesOnlyPinnedScope(t *testing.T) {
	r := testRoom(t)
	p := &Peer{ID: "Hana", room: r}
	if _, err := p.SetWork("Inspect component", []string{"/project/component"}, "Review contract", 0); err != nil {
		t.Fatal(err)
	}
	version := 0
	in := projection.Input{TeamUpdates: true, Projection: &projection.Projection{}, MaxBytes: 8192,
		RedactionVersion: func() int { return version },
		Redact:           func(s string) string { return strings.ReplaceAll(s, "private-status", "[masked]") }}
	next := func(status, feedback string) string {
		t.Helper()
		r.mu.Lock()
		r.latestStatus++
		member := r.active["Ren"]
		member.status = commandStatus{}
		member.discussion = discussionPreview{}
		if status != "" {
			member.status = commandStatus{from: "Ren", sequence: r.latestStatus, text: status}
		}
		if feedback != "" {
			member.discussion = discussionPreview{from: "Ren", sequence: r.latestStatus, text: feedback}
		}
		r.mu.Unlock()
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
	if got := next("started", ""); !strings.Contains(got, "Inspect component") {
		t.Fatal("missing scope", got)
	}
	other := &Peer{ID: "Ren", room: r}
	_, resume, err := other.Wait(0, p.ID, "")
	if err != nil || resume == nil {
		t.Fatal("dependency unavailable", err)
	}
	if got := next("started", ""); strings.Contains(got, "Inspect component") || !strings.Contains(got, "waiting") {
		t.Fatal("waiting should change only current activity", got)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	_, _ = resume(ctx)
	if got := next("done", "Looks good"); strings.Contains(got, "Inspect component") || !strings.Contains(got, "done") || !strings.Contains(got, "Looks good") || strings.Contains(got, "waiting") {
		t.Fatal("lost activity or repeated scope", got)
	}
	if got := next("", ""); strings.Contains(got, "done") || strings.Contains(got, "Looks good") || got == "" {
		t.Fatal("stale result after activity cleared", got)
	}
	in.MaxBytes = 0
	if got := next("merged", ""); got != in.Observations.Text || in.Projection.WorkBytes() != 0 {
		t.Fatal("evicted scope not restored", got)
	}
	in.MaxBytes = 8192
	if got := next("private-status", ""); strings.Contains(got, "private-status") || !strings.Contains(got, "[masked]") {
		t.Fatal("unmasked activity", got)
	}
	version++
	if got := next("done", ""); got != in.Observations.Text {
		t.Fatal("reused a stale snapshot after credential change", got)
	}
}
