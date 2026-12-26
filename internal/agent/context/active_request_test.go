// Purpose: Verify request and tool boundaries in a reduced model context.
// Pattern: Feature-level behavior tests.
// Usage: go test ./internal/agent/context.
// Related: internal/agent/context/request.go.
package context

import (
	"strings"
	"testing"

	modelapi "github.com/keonho-kim/meca/internal/agent/model"
	"github.com/keonho-kim/meca/internal/agent/tool"
)

func TestActiveRequestAppearsOnceAfterCompaction(t *testing.T) {
	objective := "Create only the requested directories and empty files."
	for _, history := range [][]modelapi.Message{
		nil,
		{{Role: "user", Content: objective}, {Role: "assistant", Content: "created empty files"}},
	} {
		request, err := Build(Input{System: "rules", Objective: objective, Memory: "Old task: implement an unrelated feature.", Messages: history, Redact: func(s string) string { return s }, MaxBytes: 20000})
		if err != nil {
			t.Fatal(err)
		}
		count := 0
		for _, m := range request.Messages {
			if m.Role == "user" && m.Content == objective {
				count++
			}
		}
		if count != 1 {
			t.Fatalf("active request count=%d: %+v", count, request.Messages)
		}

	}
}

func TestMinimalContextKeepsOneRequestAndEndsWithToolResult(t *testing.T) {
	request, err := Build(Input{Objective: "Implement this", Messages: []modelapi.Message{
		{Role: "user", Content: "Implement this"},
		{Role: "assistant", Content: "Working"},
	}, Redact: func(s string) string { return s }, MaxBytes: 10000})
	if err != nil || len(request.Messages) != 3 || request.Messages[2].Content != "Working" {
		t.Fatalf("request=%+v err=%v", request, err)
	}
}

func TestWorkEvidenceSurvivesUntilReplaced(t *testing.T) {
	history := []modelapi.Message{{Role: "user", Content: "fix"}}
	add := func(id, body string, e modelapi.Evidence) {
		e.Sources = []string{"saved-" + id}
		history = append(history, modelapi.Message{Role: "assistant", Calls: []tool.Call{{ID: id, Name: "codemode", Arguments: []byte(`{"code":"return 1"}`)}}}, modelapi.Message{Role: "tool", ToolCallID: id, ToolName: "codemode", Content: body, Evidence: &e})
	}
	add("read", "obsolete", modelapi.Evidence{Reads: []string{"file"}})
	add("fail", "diagnostic", modelapi.Evidence{Checks: []modelapi.CheckResult{{Key: "check", Exit: 1}}})
	add("change", "edited", modelapi.Evidence{Writes: []string{"file"}})
	var p Projection
	build := func() string {
		r, err := Build(Input{System: "system", Objective: "fix", Messages: history, MaxBytes: 10000, Projection: &p, Redact: func(text string) string { return text }, RedactionVersion: func() int { return 0 }})
		if err != nil {
			t.Fatal(err)
		}
		var out strings.Builder
		for _, m := range r.Messages {
			out.WriteString(m.Content)
		}
		return out.String()
	}
	if got := build(); strings.Contains(got, "obsolete") || !strings.Contains(got, "diagnostic") || !strings.Contains(got, "saved-read") {
		t.Fatal(got)
	}
	add("pass", "verified", modelapi.Evidence{Checks: []modelapi.CheckResult{{Key: "check"}}})
	if got := build(); strings.Contains(got, "diagnostic") || !strings.Contains(got, "saved-fail") || !strings.Contains(got, "verified") || history[2].Content != "obsolete" {
		t.Fatal(got)
	}
}

func TestArchiveOnlyCompletedBackedNativePairs(t *testing.T) {
	history := []modelapi.Message{{Role: "user", Content: "Review the changes."}}
	add := func(id, receipt string, exit int) {
		history = append(history, modelapi.Message{Role: "assistant", ReasoningState: []byte("signed:" + id), Calls: []tool.Call{{ID: id, Name: "codemode", Arguments: []byte(`{"code":"` + strings.Repeat(id, 200) + `"}`)}}}, modelapi.Message{Role: "tool", ToolName: "codemode", ToolCallID: id, Content: receipt, Evidence: &modelapi.Evidence{Checks: []modelapi.CheckResult{{Key: id, Exit: exit}}, Sources: []string{id}}})
	}
	add("a", `{"saved_outputs":["r1"],"written_files":["notes"],"result":"created"}`, 0)
	add("b", `{"saved_outputs":["r2"],"result":"checked"}`, 0)
	add("c", `{"saved_outputs":["r3"],"result":"broken"}`, 1)
	add("d", `{"result":"irrecoverable"}`, 0)
	history = append(history, modelapi.Message{Role: "assistant", Content: "Review complete."})
	n := len(history)
	in := Input{System: "rules", Messages: history, MaxBytes: 1 << 20, PreservePrefix: true, Projection: &Projection{}, RedactionVersion: func() int { return 0 }, Redact: func(s string) string { return s }}
	project := func() []modelapi.Message {
		t.Helper()
		r, err := Build(in)
		if err != nil {
			t.Fatal(err)
		}
		return r.Messages
	}
	first := project()
	history = append(history, modelapi.Message{Role: "user", Content: "Continue."})
	add("e", `{"saved_outputs":["r4"],"result":"in progress"}`, 0)
	in.Messages = history
	var joined strings.Builder
	var ids []string
	for _, m := range project() {
		joined.WriteString(m.Content)
		if len(m.Calls) != 0 {
			id := m.Calls[0].ID
			if string(m.ReasoningState) != "signed:"+id {
				t.Fatal("orphaned continuation", id)
			}
			ids = append(ids, id)
		}
	}
	if strings.Join(ids, ",") != "c,d,e" {
		t.Fatal(ids)
	}
	for _, s := range []string{"r1", "notes", "r2", "broken", "irrecoverable", "Review complete.", "Continue.", "in progress"} {
		if !strings.Contains(joined.String(), s) {
			t.Fatal("lost", s)
		}
	}
	in.Messages = history[:n]
	if string(first[2].ReasoningState) != "signed:a" || string(project()[2].ReasoningState) != "signed:a" {
		t.Fatal("lost prior native pair on rewind")
	}
}
