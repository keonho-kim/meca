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

func TestActiveRequestAppearsOnce(t *testing.T) {
	const goal = "Create the requested directories."
	history := []modelapi.Message{{Role: "user", Content: goal}, {Role: "assistant", Content: "Created"}}
	for _, in := range []Input{{Messages: history}, {Memory: "Prior work"}, {Memory: "Prior work", Messages: history}} {
		in.Objective, in.MaxBytes = goal, 10000
		in.Redact = func(s string) string { return s }
		req, err := Build(in)
		if err != nil {
			t.Fatal(err)
		}
		var count int
		for _, m := range req.Messages {
			if m.Role == "user" && m.Content == goal {
				count++
			}
		}
		if count != 1 || len(in.Messages) > 0 && req.Messages[len(req.Messages)-1].Content != "Created" {
			t.Fatalf("active request lost, repeated or out of order: %+v", req.Messages)
		}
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
	add("b", `{"result":"checked","sources":["r2"]}`, 0)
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

// Append one completed action and read the evidence visible at the next decision.
func toolDialogue(t *testing.T, cached bool, room int) func(string, string, *modelapi.Evidence) string {
	in := Input{System: "policy", HistoryBytes: room, Messages: []modelapi.Message{{Role: "user", Content: "compare"}},
		PreservePrefix: cached, MaxBytes: 1 << 20, Projection: &Projection{},
		RedactionVersion: func() int { return 0 }, Redact: func(s string) string { return s }}
	if cached {
		in.Pricing = modelapi.Pricing{Input: 1, Write: 1.25, Cached: 0.05}
	}
	return func(id, text string, e *modelapi.Evidence) string {
		t.Helper()
		call := tool.Call{ID: id, Name: "codemode", Arguments: []byte(`{"code":"return 1"}`)}
		in.Messages = append(in.Messages,
			modelapi.Message{Role: "assistant", Calls: []tool.Call{call}},
			modelapi.Message{Role: "tool", ToolName: call.Name, ToolCallID: id, Content: `{"result":"` + text + `"}`, Evidence: e, ResultSequence: int64(len(in.Messages)), AcknowledgesInput: true})
		req, err := BuildJournal(in)
		if err != nil {
			t.Fatal(err)
		}
		var body strings.Builder
		for _, m := range req.Messages {
			if m.Role == "tool" {
				body.WriteString(m.Content)
			}
		}
		return body.String()
	}
}

func TestFileAndCommandComparisons(t *testing.T) {
	const room = 32 << 10
	add := toolDialogue(t, false, room)
	left, right := strings.Repeat("이전", 800), strings.Repeat("신규", 800)
	a := &modelapi.Evidence{Reads: []string{"a"}, ReadKey: &[32]byte{1}}
	b := &modelapi.Evidence{Reads: []string{"b"}, ReadKey: &[32]byte{2}}
	add("left", left, a)
	add("right", right, b)
	add("recheck-left", left, a)
	checkFiles := func(body string) {
		t.Helper()
		if strings.Count(body, left) != 1 || strings.Count(body, right) != 1 {
			t.Fatal("expected one visible copy of each file")
		}
	}
	checkFiles(add("recheck-right", right, b))

	command := func(name, result string) string {
		return add(name, result, &modelapi.Evidence{Checks: []modelapi.CheckResult{{Key: name}}})
	}
	first, second := strings.Repeat("view", 3600), strings.Repeat("index", 350)
	command("view", first)
	pair := command("index", second)
	if !strings.Contains(pair, first) || !strings.Contains(pair, second) {
		t.Fatal("consecutive command selections never appeared together")
	}
	// The commands fit each other, but their combined bodies plus the two
	// active reads would exceed the preview budget. Keep the files first.
	near := command("large", strings.Repeat("x", room-4096))
	checkFiles(near)
	if strings.Contains(near, second) {
		t.Fatal("comparison displaced active file views")
	}
	log := strings.Repeat("ok", room/2-32)
	latest := command("check", log)
	if !strings.Contains(latest, log) || strings.Contains(latest, first) || strings.Contains(latest, second) {
		t.Fatal("expected only the latest command output when both no longer fit")
	}
	handoff := add("handoff", "", nil)
	checkFiles(handoff)
	if strings.Contains(handoff, log) {
		t.Fatal("consumed command retained")
	}
	after := add("edit", "", &modelapi.Evidence{Writes: []string{"b"}})
	if strings.Contains(after, left) || strings.Contains(after, right) || !strings.Contains(after, tool.HistoryCall(1)) {
		t.Fatal("edit did not replace the comparison with recoverable receipts")
	}
}

func TestAdjacentFileBatchesRemainComparable(t *testing.T) {
	add := toolDialogue(t, true, 1<<20)
	a, b := strings.Repeat("a", 18000), strings.Repeat("b", 24000)
	first := &modelapi.Evidence{Reads: []string{"a", "b"}, ReadKey: &[32]byte{1}}
	add("first", a, first)
	pair := add("second", b, &modelapi.Evidence{Reads: []string{"c", "d"}, ReadKey: &[32]byte{2}})
	if !strings.Contains(pair, a) || !strings.Contains(pair, b) {
		t.Fatal("second batch evicted the first")
	}
	third := strings.Repeat("c", 74000)
	if all := add("third", third, &modelapi.Evidence{Reads: []string{"e"}}); !strings.Contains(all, a) || !strings.Contains(all, b) || !strings.Contains(all, third) {
		t.Fatal("discarded a live view despite available context")
	}
	if again := add("again", a, first); strings.Count(again, a) != 1 || !strings.Contains(again, b) {
		t.Fatal("read replay lost or duplicated evidence")
	}
}

func TestConsecutiveCommandComparisonsProtectReusedPrefix(t *testing.T) {
	add := toolDialogue(t, true, 1<<20)
	command := func(name string) string {
		return add(name, strings.Repeat(name, 800), &modelapi.Evidence{Checks: []modelapi.CheckResult{{Key: name}}})
	}
	command("first")
	previous := command("second")
	if !strings.HasPrefix(command("third"), previous) {
		t.Fatal("discarding the first command would invalidate the more valuable cached comparison")
	}
}

func TestCachedComparisonSurvivesOnlyIndependentWrites(t *testing.T) {
	for _, cached := range []bool{false, true} {
		add := toolDialogue(t, cached, 1<<20)
		source := strings.Repeat("source", 600)
		read := &modelapi.Evidence{Reads: []string{"original"}, ReadKey: &[32]byte{1}}
		add("view", source, read)
		add("details", strings.Repeat("x", 400), nil)
		after := add("new", "", &modelapi.Evidence{Writes: []string{"copy"}})
		if strings.Contains(after, source) != cached {
			t.Fatal("wrong independent read lifetime", cached)
		}
		if again := add("recheck", source, read); strings.Count(again, source) != 1 {
			t.Fatal("repeated read lost or duplicated", cached)
		}
		stale := add("edit", "", &modelapi.Evidence{Writes: []string{"original"}})
		if strings.Contains(stale, source) || !strings.Contains(stale, tool.HistoryCall(1)) {
			t.Fatal("stale or missing source", cached)
		}
	}
}
