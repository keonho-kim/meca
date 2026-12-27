// Purpose: Keep current contribution facts fresh and separate from retained conversation history.
// Pattern: Context ownership regression test.
// Usage: Context tests replace work observations across ordinary and summarized requests.
// Related: internal/agent/context/request.go, internal/agent/context/projection.go.
package context

import (
	"strings"
	"testing"

	modelapi "github.com/keonho-kim/meca/internal/agent/model"
)

func TestCurrentTeamWorkReplacesOnlyTransientContext(t *testing.T) {
	history := []modelapi.Message{{Role: "user", Content: "Build the service"}}
	var projection Projection
	in := Input{System: "rules", Messages: history, Memory: "Earlier completed work", Objective: history[0].Content, MaxBytes: 1 << 20, Projection: &projection, RedactionVersion: func() int { return 0 }, Redact: func(s string) string { return s }, Observations: modelapi.WorkView{Text: "Hana owns api/"}}
	first, err := Build(in)
	if err != nil {
		t.Fatal(err)
	}
	in.Messages = append(in.Messages, modelapi.Message{Role: "assistant", Content: "Noted"})
	next, err := Build(in)
	if err != nil || next.Messages[len(first.Messages)-1].Content != "Hana owns api/" || next.Messages[len(next.Messages)-1].Content != "Noted" {
		t.Fatal("unchanged team context broke the prior request prefix", err)
	}
	in.Observations.Text = "Ren owns tests/"
	second, err := Build(in)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(first.Messages[len(first.Messages)-1].Content, "Hana") || !strings.Contains(second.Messages[len(second.Messages)-1].Content, "Ren") {
		t.Fatal("work observations mutated or stayed stale")
	}
	if !second.Messages[len(second.Messages)-1].TransientObservation {
		t.Fatal("old team observations can persist in provider caches")
	}
	if len(history) != 1 || history[0].Content != "Build the service" {
		t.Fatal("working state mutated the conversation")
	}
}

func TestTeamWorkFollowsCredentialChanges(t *testing.T) {
	var projection Projection
	version := 0
	in := Input{System: "rules", MaxBytes: 1 << 20, Projection: &projection, Observations: modelapi.WorkView{Text: "Hana owns api/"}, RedactionVersion: func() int { return version }}
	in.Redact = func(text string) string {
		if version > 0 {
			return strings.ReplaceAll(text, "api/", "[masked]")
		}
		return text
	}
	for _, want := range []string{"Hana owns api/", "Hana owns [masked]"} {
		request, err := Build(in)
		if err != nil || !strings.Contains(request.Messages[len(request.Messages)-1].Content, want) {
			t.Fatal("unexpected work observation", err)
		}
		version++
	}
	in.Observations.Text = ""
	request, err := Build(in)
	if err != nil || strings.Contains(request.Messages[len(request.Messages)-1].Content, "Hana owns") {
		t.Fatal("removed observation still present", err)
	}
}

func TestTeamUpdatesOutliveCommandStatus(t *testing.T) {
	in := Input{Projection: &Projection{}, TeamUpdates: true, System: "rules", MaxBytes: 4096, Redact: func(s string) string { return s }, RedactionVersion: func() int { return 0 },
		Messages: []modelapi.Message{{Role: "user", Content: "task"}}, Observations: modelapi.WorkView{Text: "peer update"}, CommandStatus: "pending process"}
	build := func() string {
		t.Helper()
		req, err := Build(in)
		if err != nil {
			t.Fatal(err)
		}
		var text strings.Builder
		for _, m := range req.Messages {
			text.WriteString(m.Content + "\n")
		}
		return text.String()
	}
	if !strings.Contains(build(), "pending process") {
		t.Fatal("missing active process")
	}
	in.Messages = append(in.Messages, modelapi.Message{Role: "assistant", Content: "decision"})
	in.CommandStatus = ""
	in.Observations.Text = "peer completed"
	next := build()
	before, after, found := strings.Cut(next, "decision")
	if !found || strings.Contains(next, "pending process") || !strings.Contains(before, "peer update") || !strings.Contains(after, "peer completed") {
		t.Fatal("command persisted or peer decisions moved", next)
	}
	in.TeamUpdates = false
	if next := build(); strings.Contains(next, "peer update") || !strings.Contains(next, "peer completed") {
		t.Fatal("expected only the latest team state", next)
	}
}

func TestTeamKeepsOnlyUsefulStatusHistory(t *testing.T) {
	for _, tc := range []struct {
		name                  string
		measured, read, write int64
		keep                  bool
	}{
		{"explicit miss", 1000, 0, 0, false},
		{"cache read", 1000, 800, 0, true},
		{"cache fill", 1000, 0, 800, true},
		{"unreported", 0, 0, 0, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := &Projection{}
			in := Input{TeamUpdates: true, Projection: p, MaxBytes: 4096, RedactionVersion: func() int { return 0 }, Redact: func(s string) string { return s }, Messages: []modelapi.Message{{Role: "user", Content: "task"}}}
			usage := &modelapi.TokenUsage{Input: 1000, CacheRead: tc.read, CacheWrite: tc.write, Breakdown: modelapi.Breakdown{MeasuredInput: tc.measured}}
			for i, state := range []string{"waiting", "working", "finished"} {
				in.Observations.Text = state
				req, err := BuildJournal(in)
				if err != nil {
					t.Fatal(err)
				}
				if got := req.Messages[len(req.Messages)-1].Content; got != state {
					t.Fatal("current state missing", got)
				}
				var prior bool
				for _, m := range req.Messages {
					prior = prior || m.Content == "waiting"
				}
				if prior != (i < 2 || tc.keep) {
					t.Fatal("wrong status history", req.Messages)
				}
				p.ObserveCache(usage)
				in.Messages = append(in.Messages, modelapi.Message{Role: "assistant", Content: "independent work"})
			}
		})
	}
}
