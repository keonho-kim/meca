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

// Decisions use the same result, but only one has a reusable tail at risk.
func TestReceiptPreservesMoreValuableCachedTail(t *testing.T) {
	for _, tail := range []string{"", strings.Repeat("reviewed note ", 250)} {
		result := `{"result":"` + strings.Repeat("b", 3400) + `"}`
		in := Input{PreservePrefix: true, Pricing: modelapi.Pricing{Input: 1, Write: 1.25, Cached: 0.05}, Projection: &Projection{}, MaxBytes: 1 << 20, RedactionVersion: func() int { return 0 }, Redact: func(s string) string { return s }}
		in.Messages = []modelapi.Message{
			{Role: "user", Content: "check"},
			{Role: "assistant", Calls: []tool.Call{{ID: "one", Name: "codemode", Arguments: []byte(`{"code":"return findings"}`)}}},
			{Role: "tool", ToolName: "codemode", ToolCallID: "one", ResultSequence: 10, Content: result},
		}
		if tail != "" {
			in.Messages = append(in.Messages, modelapi.Message{Role: "system", Content: tail})
		}
		first, err := Build(in)
		if err != nil || first.Messages[3].Content != result {
			t.Fatal("first delivery", err)
		}
		for range 2 {
			in.Messages = append(in.Messages, modelapi.Message{Role: "assistant", Content: "reviewed"})
			next, err := Build(in)
			if err != nil {
				t.Fatal(err)
			}
			body := next.Messages[3].Content
			if tail != "" && body != result || tail == "" && !strings.Contains(body, tool.HistoryCall(10)) {
				t.Fatal("unexpected history rewrite", len(tail), len(body))
			}
		}
		in.Messages = in.Messages[:3]
		restored, err := Build(in)
		if err != nil || restored.Messages[3].Content != result {
			t.Fatal("rewound before result was consumed", err)
		}
	}
}

func TestCoordinationKeepsLatestFileView(t *testing.T) {
	view := `{"result":"` + strings.Repeat("line", 2000) + `"}`
	p := &Projection{}
	in := Input{System: "test", Messages: []modelapi.Message{{Role: "user", Content: "edit"}}, MaxBytes: 1 << 20, Projection: p, RedactionVersion: func() int { return 0 }, Redact: func(s string) string { return s }}
	add := func(id, body string, e *modelapi.Evidence) string {
		in.Messages = append(in.Messages, modelapi.Message{Role: "assistant", Calls: []tool.Call{{ID: id, Name: "codemode", Arguments: []byte(`{"code":"return 1"}`)}}},
			modelapi.Message{Role: "tool", ToolName: "codemode", ToolCallID: id, Content: body, ResultSequence: 4, Evidence: e, AcknowledgesInput: true})
		req, err := Build(in)
		if err != nil {
			t.Fatal(err)
		}
		return req.Messages[3].Content
	}
	if add("read", view, &modelapi.Evidence{Reads: []string{"a"}}) != view || add("report", "{}", nil) != view {
		t.Fatal("report discarded active file content")
	}
	if got := add("edit", "{}", &modelapi.Evidence{Writes: []string{"a"}}); !strings.Contains(got, tool.HistoryCall(4)) {
		t.Fatal("missing original after edit")
	}
}

func TestCompareReadsSurviveAlternationUntilTheEdit(t *testing.T) {
	p := new(Projection)
	in := Input{System: "policy", Messages: []modelapi.Message{{Role: "user", Content: "compare"}},
		MaxBytes: 1 << 20, Projection: p, RedactionVersion: func() int { return 0 }, Redact: func(s string) string { return s }}
	var req modelapi.Request
	add := func(id, body string, e *modelapi.Evidence) {
		t.Helper()
		in.Messages = append(in.Messages,
			modelapi.Message{Role: "assistant", Calls: []tool.Call{{ID: id, Name: "codemode", Arguments: []byte(`{"code":"return 1"}`)}}},
			modelapi.Message{Role: "tool", ToolName: "codemode", ToolCallID: id, Content: body, ResultSequence: int64(len(in.Messages)), Evidence: e, AcknowledgesInput: true})
		var err error
		req, err = BuildJournal(in)
		if err != nil {
			t.Fatal(err)
		}
	}
	left, right := strings.Repeat("이전", 800), strings.Repeat("신규", 800)
	for i, text := range []string{left, right, left, right} {
		name := string(rune('a' + i%2))
		add(string(rune('1'+i)), `{"result":"`+text+`"}`, &modelapi.Evidence{Reads: []string{name}, ReadKey: &[32]byte{name[0]}})
		var a, b int
		for _, m := range req.Messages {
			if strings.Contains(m.Content, left) {
				a++
			}
			if strings.Contains(m.Content, right) {
				b++
			}
		}
		if i > 0 && (a != 1 || b != 1) {
			t.Fatalf("comparison %d exposes %d and %d copies", i, a, b)
		}
	}
	// A successful command and a file comparison have different lifetimes.
	log := strings.Repeat("ok", tool.InlineOutputBytes/2-32)
	add("check", `{"result":"`+log+`"}`, &modelapi.Evidence{Checks: []modelapi.CheckResult{{Key: "check"}}})
	if !strings.Contains(req.Messages[len(req.Messages)-1].Content, log) {
		t.Fatal("latest check not delivered")
	}
	add("handoff", "{}", nil)
	if !strings.Contains(req.Messages[3].Content, left) || !strings.Contains(req.Messages[5].Content, right) ||
		strings.Contains(req.Messages[len(req.Messages)-3].Content, log) {
		t.Fatal("consumed command displaced file comparison")
	}
	add("write", "{}", &modelapi.Evidence{Writes: []string{"b"}})
	for _, m := range req.Messages {
		if strings.Contains(m.Content, left) || strings.Contains(m.Content, right) {
			t.Fatal("retired comparison expanded again after edit")
		}
	}
}
