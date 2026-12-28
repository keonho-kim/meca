// Purpose: Verify context-capacity recovery compacts once and never replays an executed tool.
// Pattern: Runtime integration test with deterministic provider and memory boundaries.
// Usage: go test ./internal/agent/run -run TestCapacity.
// Related: internal/agent/run/memory.go, internal/agent/compact/controller.go.
package run

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/keonho-kim/meca/internal/agent/compact"
	"github.com/keonho-kim/meca/internal/agent/inference"
	modelapi "github.com/keonho-kim/meca/internal/agent/model"
	"github.com/keonho-kim/meca/internal/agent/prompt"
	runrecord "github.com/keonho-kim/meca/internal/agent/record"
	"github.com/keonho-kim/meca/internal/diagnostics"
	"github.com/keonho-kim/meca/internal/provider/connection"
	"github.com/keonho-kim/meca/internal/provider/httpclient"
)

func TestRequestBudgetDiagnostics(t *testing.T) {
	var output bytes.Buffer
	sink, err := diagnostics.New(diagnostics.Options{Writer: &output, Level: slog.LevelDebug, Redact: func(s string) string { return s }})
	if err != nil {
		t.Fatal(err)
	}
	ctx := diagnostics.WithSink(t.Context(), sink)
	usage := &modelapi.TokenUsage{Input: 3200, CacheRead: 2800, Output: 70}
	cases := []struct {
		window, threshold any
		budget            modelapi.InputBudget
	}{
		{1048576.0, 419431.0, modelapi.InputBudget{Window: 1 << 20, OutputTokens: 16384, OutputLimitOmitted: true}},
		{65536.0, 47841.0, modelapi.InputBudget{Window: 65536, OutputTokens: 16384}},
		{nil, nil, modelapi.InputBudget{OutputTokens: 16384, OutputLimitOmitted: true}},
	}
	for _, tc := range cases {
		g := &runrecord.Generation{Role: inference.Agent, Context: measuredContext(modelapi.Request{}, tc.budget, 0, usage)}
		logEvent(ctx, runrecord.Event{Kind: "usage", Generation: g, Usage: usage}, "session")
	}
	if err := sink.Close(); err != nil {
		t.Fatal(err)
	}
	decoder := json.NewDecoder(&output)
	for _, tc := range cases {
		var row map[string]any
		if err := decoder.Decode(&row); err != nil || row["input_tokens"] != 3200.0 || row["context_window"] != tc.window ||
			row["compact_threshold"] != tc.threshold || row["output_budget"] != 16384.0 || row["output_limit_omitted"] != tc.budget.OutputLimitOmitted || row["output_tokens"] != 70.0 {
			t.Fatalf("inconsistent request accounting: %v %v", row, err)
		}
	}
}

type capacityGenerator struct {
	base          *generator
	failed        bool
	summaries     int
	activeRequest string
}

func (g *capacityGenerator) Generate(ctx context.Context, r modelapi.Request, emit func(modelapi.Event) error) error {
	if len(r.Tools) == 0 {
		g.summaries++
		var input struct{ ActiveRequest string }
		if err := json.Unmarshal([]byte(r.Messages[1].Content), &input); err != nil {
			return err
		}
		g.activeRequest = input.ActiveRequest
		return emit(modelapi.Event{Delta: "- Request: Read a.\n- Result: The file was observed.\n- Next: Report the observation.", Done: true})
	}
	if len(g.base.requests) == 1 && !g.failed {
		g.failed = true
		return &modelapi.ContextLimitError{}
	}
	return g.base.Generate(ctx, r, emit)
}

type capacityStore struct {
	journal
	memory compact.Memory
}

func (*capacityStore) AddContextTokens(context.Context, string, compact.TokenCount) error { return nil }
func (s *capacityStore) Memory(context.Context, string) (compact.Memory, error)           { return s.memory, nil }
func (s *capacityStore) MemoryWatermark(context.Context, string, int64) (compact.Watermark, error) {
	return compact.Watermark{Timeline: int64(len(s.messages)), Usage: int64(len(s.messages))}, nil
}
func (*capacityStore) CompactionBoundary(_ context.Context, _ string, through int64, _ int) (int64, error) {
	return through, nil
}
func (s *capacityStore) MemoryRecords(_ context.Context, _ string, after, through int64) ([]compact.Record, int64, error) {
	var records []compact.Record
	for i := after; i < through; i++ {
		body, err := json.Marshal(s.messages[i])
		if err != nil {
			return nil, 0, err
		}
		records = append(records, compact.Record{Sequence: i + 1, Role: s.messages[i].Role, Text: string(body)})
	}
	return records, through, nil
}
func (s *capacityStore) InstallMemory(_ context.Context, _ string, _ int, m compact.Memory) error {
	s.memory = m
	return nil
}
func (s *capacityStore) ContextMessages(_ context.Context, _ string, after int64, _ int, _ bool, _ func(int) error) ([]modelapi.Message, error) {
	return append([]modelapi.Message(nil), s.messages[after:]...), nil
}

func TestCapacityCompactionDoesNotReplayRead(t *testing.T) {
	base := &generator{replies: []string{nativeCall("inspect_fixture", map[string]any{"path": "a"}), "Observed the file"}}
	g := &capacityGenerator{base: base}
	e := &executor{}
	store := &capacityStore{journal: journal{messages: []modelapi.Message{{Role: "user", Content: "Old request: implement a different project"}}}}
	r := fixture(base, e, &store.journal)
	r.Generator = g
	r.Journal = store
	r.Memory = &compact.Controller{Repository: store, Session: r.Session, Model: r.Model, Prompt: prompt.Defaults().Compaction, Settings: compact.Defaults(), Redact: r.Redact}
	result, err := r.Run(context.Background(), "Read a", emit)
	if g.activeRequest != "Read a" {
		t.Fatal("active request missing from compaction input")
	}
	last := base.requests[len(base.requests)-1].Messages
	if !strings.HasSuffix(last[len(last)-1].Content, "Read a") {
		t.Fatal("current request missing after compaction")
	}
	if err != nil || result.Status != runrecord.Answered || e.executed != 1 || g.summaries != 1 || recordedModelCalls(&store.journal) != 4 {
		t.Fatalf("result=%+v executions=%d summaries=%d calls=%d err=%v", result, e.executed, g.summaries, recordedModelCalls(&store.journal), err)
	}
}

func TestRefitBeforeCompaction(t *testing.T) {
	for _, kind := range []connection.ProviderKind{connection.LiteLLM, connection.OpenRouter} {
		t.Run(string(kind), func(t *testing.T) { testRefitBeforeCompaction(t, kind) })
	}
}

func testRefitBeforeCompaction(t *testing.T, kind connection.ProviderKind) {
	const input, window = 5000, 8192
	var limits []int
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Output   int `json:"max_tokens"`
			Messages []modelapi.Message
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Error(err)
			return
		}
		if !strings.Contains(body.Messages[len(body.Messages)-1].Content, "Give the result") {
			t.Error("request changed during budget recovery")
		}
		limits = append(limits, body.Output)
		if len(limits) == 1 {
			if kind == connection.OpenRouter {
				if body.Output != 0 {
					t.Error("automatic request restricted provider choice")
				}
				body.Output = 4096
			}
			w.WriteHeader(http.StatusBadRequest)
			fmt.Fprintf(w, `{"error":{"message":"This model's maximum context length is %d tokens. You requested %d output tokens and your prompt contains %d input tokens, for a total of %d tokens."}}`, window, body.Output, input, input+body.Output)
			return
		}
		fmt.Fprint(w, `{"choices":[{"message":{"content":"ok"},"finish_reason":"stop"}]}`)
	}))
	defer server.Close()
	conn, err := connection.New(kind, server.URL)
	if err != nil {
		t.Fatal(err)
	}
	client, err := httpclient.NewClient(conn, "")
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	r := fixture(nil, &executor{}, &journal{})
	r.Generator = client
	for range 2 {
		if result, err := r.Run(t.Context(), "Give the result", emit); err != nil || result.Text != "ok" {
			t.Fatal(result, err)
		}
	}
	if len(limits) != 3 || kind == connection.LiteLLM && limits[0] <= window-input || limits[1] != window-input || limits[2] != limits[0] {
		t.Fatal("expected only the rejected execution to refit", limits)
	}
}
