// Purpose: Verify reusable history projections invalidate on pairing, redaction and source changes.
// Pattern: Context boundary tests.
// Usage: go test ./internal/agent/context.
// Related: internal/agent/context/projection.go, internal/agent/context/request.go.
package context

import (
	"strings"
	"testing"

	modelapi "github.com/keonho-kim/meca/internal/agent/model"
	toolapi "github.com/keonho-kim/meca/internal/agent/tool"
)

func TestProjectionPairsToolsAndRefreshesRedaction(t *testing.T) {
	var p Projection
	version := 0
	in := Input{System: "system", MaxBytes: 16 * 1024 * 1024, Projection: &p, RedactionVersion: func() int { return version }, Redact: func(s string) string {
		if version > 0 {
			return strings.ReplaceAll(s, "secret", "masked")
		}
		return s
	}}
	in.Messages = []modelapi.Message{{Role: "assistant", Calls: []toolapi.Call{{ID: "one", Name: "execute_command", Arguments: []byte(`{"command":"pwd"}`)}}}}
	first, err := Build(in)
	if err != nil {
		t.Fatal(err)
	}
	if first.Messages[1].Role != "user" {
		t.Fatal("unpaired call escaped")
	}
	in.Messages = append(in.Messages, modelapi.Message{Role: "tool", ToolCallID: "one", ToolName: "execute_command", Content: "secret"})
	paired, err := Build(in)
	if err != nil {
		t.Fatal(err)
	}
	if paired.Messages[1].Role != "assistant" {
		t.Fatal("completed group was not reprojected")
	}
	version++
	got, err := Build(in)
	if err != nil {
		t.Fatal(err)
	}
	if got.Messages[2].Content != "masked" {
		t.Fatal("stale redaction")
	}
	in.Messages = []modelapi.Message{{Role: "user", Content: "replacement"}}
	got, err = Build(in)
	if err != nil || len(got.Messages) != 2 || got.Messages[1].Content != "replacement" {
		t.Fatalf("reset: %+v %v", got, err)
	}
}

func TestSuccessfulLargeScriptKeepsReceiptsAndOriginal(t *testing.T) {
	args := []byte(`{"code":"` + strings.Repeat("x", toolapi.InlineEvidenceBytes) + `"}`)
	in := Input{MaxBytes: 1 << 20, Projection: &Projection{}, RedactionVersion: func() int { return 0 }, Redact: func(s string) string { return s }, Messages: []modelapi.Message{
		{Role: "assistant", ReasoningState: []byte(`[{"type":"custom_tool_call"}]`), Calls: []toolapi.Call{{Name: "codemode", ID: "one", Arguments: args}}},
		{Role: "tool", ToolName: "codemode", ToolCallID: "one", CompactScript: true, Content: `{"status":"completed","written_files":["app.js"]}`},
	}}
	req, err := Build(in)
	if err != nil {
		t.Fatal(err)
	}
	if len(req.Messages[1].ReasoningState) > 0 || len(in.Messages[0].ReasoningState) == 0 || len(req.Messages[1].Calls[0].Arguments) >= len(args) || len(in.Messages[0].Calls[0].Arguments) != len(args) || req.Messages[2].Content != in.Messages[1].Content {
		t.Fatal("receipt or original lost")
	}
	in.Messages[1].CompactScript = false
	in.Messages[1].Content = `{"status":"error","written_files":["app.js"]}`
	req, err = Build(in)
	if err != nil || len(req.Messages[1].ReasoningState) == 0 || len(req.Messages[1].Calls[0].Arguments) != len(args) {
		t.Fatal("failure needs original script", err)
	}
}

func TestProjectionFailureAndCredentialChange(t *testing.T) {
	var p Projection
	version := 0
	in := Input{Projection: &p, MaxBytes: 16 * 1024 * 1024, RedactionVersion: func() int { return version }, Redact: func(s string) string { return s }}
	in.Messages = []modelapi.Message{{}}
	for range 2 {
		if _, err := Build(in); err == nil {
			t.Fatal("invalid message was cached after a failed projection")
		}
	}
	in.Messages = []modelapi.Message{{Role: "assistant", Content: "secret"}}
	changed := false
	in.Redact = func(s string) string {
		if s == "secret" && !changed {
			changed = true
			version++
			return s
		}
		return strings.ReplaceAll(s, "secret", "masked")
	}
	got, err := Build(in)
	if err != nil {
		t.Fatal(err)
	}
	if got.Messages[1].Content != "masked" {
		t.Fatal("credential change escaped request invalidation")
	}
}

func TestProjectionInvalidatesNativeSourceBinding(t *testing.T) {
	var projection Projection
	in := Input{Projection: &projection, MaxBytes: 1 << 20, RedactionVersion: func() int { return 0 }, Redact: func(s string) string { return s }}
	in.Messages = []modelapi.Message{{Role: "assistant", Content: "reply", ReasoningState: []byte(`[]`), ProviderID: "first", ModelID: "first-model"}}
	if _, err := Build(in); err != nil {
		t.Fatal(err)
	}
	for _, change := range []string{"provider", "model"} {
		if change == "provider" {
			in.Messages[0].ProviderID = "second"
		} else {
			in.Messages[0].ModelID = "second-model"
		}
		request, err := Build(in)
		if err != nil {
			t.Fatal(err)
		}
		got := request.Messages[len(request.Messages)-1]
		if got.ProviderID != in.Messages[0].ProviderID || got.ModelID != in.Messages[0].ModelID {
			t.Fatalf("%s change reused another native source: %s/%s", change, got.ProviderID, got.ModelID)
		}
	}
}

func TestJournalReplacesOnlyInvalidatedEvidence(t *testing.T) {
	var p Projection
	version := 0
	in := Input{
		System: "Policy", MaxBytes: 1 << 20, Projection: &p,
		RedactionVersion: func() int { return version },
		Redact: func(s string) string {
			if version != 0 {
				return strings.ReplaceAll(s, "private", "masked")
			}
			return s
		},
		Messages: []modelapi.Message{
			{Role: "user", Content: "private"},
			{Role: "assistant", Calls: []toolapi.Call{{ID: "id", Name: "codemode", Arguments: []byte(`{"code":"return 42"}`)}}},
		},
	}
	build := func() modelapi.Request {
		t.Helper()
		req, err := BuildJournal(in)
		if err != nil {
			t.Fatal(err)
		}
		return req
	}
	held := build()
	in.Messages = append(in.Messages, modelapi.Message{Role: "tool", ToolCallID: "id", ToolName: "codemode", Content: "fresh", TransientObservation: true})
	first := build()
	if first.Messages[2].Role != "assistant" || first.Messages[3].Content != "fresh" {
		t.Fatal("late native result was not paired")
	}
	p.Reclaim(first.Messages)
	in.Messages[2].Content = "receipt"
	in.Messages[2].TransientObservation = false
	p.ForgetMessage(2)
	in.Messages = append(in.Messages, modelapi.Message{Role: "assistant", Content: "response"})
	second := build()
	if second.Messages[3].Content != "receipt" || second.Messages[4].Content != "response" {
		t.Fatal("stale evidence after replacement")
	}
	p.Reclaim(second.Messages)
	version++
	if got := build(); got.Messages[1].Content != "masked" || held.Messages[1].Content != "private" || held.Messages[2].Role != "user" {
		t.Fatal("old request changed or masks leaked")
	}
	in.Messages = []modelapi.Message{{Role: "user", Content: "new task"}}
	other, err := Build(in)
	if err != nil || len(other.Messages) != 2 || other.Messages[1].Content != "new task" {
		t.Fatal("independent input reused the journal", err)
	}
}

func TestReleaseReceiptsKeepsFirstCopyAndLastResult(t *testing.T) {
	var p Projection
	in := Input{System: "compare", MaxBytes: 1 << 20, Projection: &p, RedactionVersion: func() int { return 1 }, Redact: func(s string) string { return s }}
	body := `{"result":"` + strings.Repeat("full text", 1024) + `"}`
	for n, id := range []string{"first", "repeat", "last"} {
		in.Messages = append(in.Messages, modelapi.Message{Role: "assistant", Calls: []toolapi.Call{{ID: id, Name: "codemode", Arguments: []byte(`{"code":"return 1"}`)}}},
			modelapi.Message{Role: "tool", Content: body, ToolCallID: id, ToolName: "codemode", AcknowledgesInput: true, ResultSequence: int64(n + 1), Evidence: &modelapi.Evidence{Reads: []string{"a"}, ReadKey: &[32]byte{1}}})
		if _, err := BuildJournal(in); err != nil {
			t.Fatal(err)
		}
	}
	if p.ReleaseReceipts(in.Messages) <= 0 || in.Messages[1].Content != body || !strings.Contains(in.Messages[3].Content, toolapi.HistoryCall(2)) || in.Messages[5].Content != body {
		t.Fatal("must only release a duplicate with its committed receipt")
	}
	req, err := BuildJournal(in)
	if err != nil || req.Messages[2].Content != body || !strings.Contains(req.Messages[4].Content, toolapi.HistoryCall(2)) {
		t.Fatal("lost evidence after reclaim", err)
	}
}

func TestProviderMissRepricesPreviouslyCachedLog(t *testing.T) {
	var p Projection
	body := `{"result":"` + strings.Repeat("verified", 1024) + `"}`
	in := Input{System: "test", MaxBytes: 1 << 20, Projection: &p, PreservePrefix: true, Pricing: modelapi.Pricing{Input: 1, Cached: 0.05}, RedactionVersion: func() int { return 1 }, Redact: func(s string) string { return s }}
	in.Messages = []modelapi.Message{{Role: "assistant", Calls: []toolapi.Call{{ID: "one", Name: "codemode", Arguments: []byte(`{"code":"return 1"}`)}}},
		{Role: "tool", Content: body, ToolCallID: "one", ToolName: "codemode", AcknowledgesInput: true, ResultSequence: 9},
		{Role: "system", Content: strings.Repeat("additional evidence", 300)}}
	if _, err := BuildJournal(in); err != nil {
		t.Fatal(err)
	}
	in.Messages = append(in.Messages, modelapi.Message{Role: "assistant", Content: "seen"})
	before, err := BuildJournal(in)
	if err != nil || before.Messages[2].Content != body {
		t.Fatal("initial cached prefix lost", err)
	}
	p.ObserveCache(&modelapi.TokenUsage{Input: 5000, Breakdown: modelapi.Breakdown{MeasuredInput: 5000}})
	after, err := BuildJournal(in)
	if err != nil || !strings.Contains(after.Messages[2].Content, toolapi.HistoryCall(9)) {
		t.Fatal("still paying for a measured miss", err)
	}
}
