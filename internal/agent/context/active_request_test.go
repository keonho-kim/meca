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
