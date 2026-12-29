// Purpose: Exercise rejected browser pages through HTTP generation, SQLite compaction and forward-only continuation.
// Pattern: Scripted local provider with a deterministic page fixture or an opt-in real Chrome session.
// Usage: go test ./internal/agent/run -run TestBrowserCompactionFlow; MECA_TEST_NATIVE_COMPACTION=1 exercises Chrome.
// Related: internal/storage/sqlite/memory_boundary.go, internal/tools/browser/paging.go, internal/provider/httpclient/request.go.
package run

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/keonho-kim/meca/internal/agent/compact"
	modelapi "github.com/keonho-kim/meca/internal/agent/model"
	"github.com/keonho-kim/meca/internal/agent/modeltest"
	runrecord "github.com/keonho-kim/meca/internal/agent/record"
	toolapi "github.com/keonho-kim/meca/internal/agent/tool"
	"github.com/keonho-kim/meca/internal/policy"
	"github.com/keonho-kim/meca/internal/provider/connection"
	"github.com/keonho-kim/meca/internal/provider/httpclient"
	"github.com/keonho-kim/meca/internal/storage/sqlite"
	nativebrowser "github.com/keonho-kim/meca/internal/tools/browser"
	"github.com/keonho-kim/meca/internal/tools/local"
	"github.com/keonho-kim/meca/internal/tools/local/catalogtest"
)

type inspectTools struct {
	*executor
	otherTool bool
}

func (e inspectTools) Definitions() []toolapi.Definition {
	return catalogtest.Only(toolapi.BrowserInspect, "search_skills")
}

func (e inspectTools) ObservationCursors(context.Context) ([]toolapi.ObservationCursor, error) {
	page := e.executed
	if e.otherTool && page >= 3 {
		page--
	}
	if page == 0 || page > 2 {
		return nil, nil
	}
	return []toolapi.ObservationCursor{{Tool: toolapi.BrowserInspect, Cursor: fmt.Sprintf("page%d", page)}}, nil
}

func TestBrowserCompactionFlow(t *testing.T) {
	t.Run("unread", func(t *testing.T) { testBrowserCompaction(t, false) })
	t.Run("after unrelated tool", func(t *testing.T) { testBrowserCompaction(t, true) })
}

func testBrowserCompaction(t *testing.T, otherTool bool) {
	const summaryPrompt = "COMPACTION_FIXTURE"
	ctx := t.Context()
	project, home := t.TempDir(), t.TempDir()
	sessions, err := sqlite.OpenSessions(filepath.Join(home, "sessions"))
	if err != nil {
		t.Fatal(err)
	}
	db, err := sessions.Create(ctx, project, project)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	id := db.Session().ID
	if err := db.AppendMessage(ctx, id, modelapi.Message{Role: "user", Content: "archive this earlier discussion"}); err != nil {
		t.Fatal(err)
	}

	// Simulate the wire exchange: inspect, continue, reject the second page, summarize, resume, finish.
	step := 0
	var pinned struct {
		Next string `json:"nextCursor"`
		Text string `json:"text"`
	}
	var pending, system, contract string
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		step++
		phase := step
		if otherTool && step > 3 {
			phase--
		}
		var req struct {
			Max      int `json:"max_tokens"`
			Messages []struct{ Role, Content string }
			Tools    []json.RawMessage
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Error(err)
			w.WriteHeader(500)
			return
		}
		toolResult := ""
		var live []toolapi.ObservationCursor
		for _, m := range req.Messages {
			if strings.Contains(m.Content, "NEVER_REQUESTED_SUFFIX") {
				t.Errorf("step %d received the whole source", step)
			}
			if m.Role == "tool" {
				toolResult = m.Content
			}
			if step >= 3 && strings.Contains(m.Content, "PAGE_ONE_BODY") {
				t.Errorf("step %d replayed consumed page one", step)
			}
			if strings.HasPrefix(m.Content, "Unread observations.") {
				_, data, _ := strings.Cut(m.Content, "\n")
				if err := json.Unmarshal([]byte(data), &live); err != nil {
					t.Error(err)
				}
			}
		}
		answer := func(text string) {
			fmt.Fprintf(w, `{"choices":[{"message":{"content":%q},"finish_reason":"stop"}]}`, text)
		}
		call := func(name string, args map[string]any) {
			b, _ := json.Marshal(args)
			body := modeltest.Observe(toolapi.Call{Name: name, ID: "page", Arguments: b}).Arguments
			fmt.Fprintf(w, `{"choices":[{"message":{"tool_calls":[{"id":"call_%d","type":"function","function":{"name":"codemode","arguments":%q}}]},"finish_reason":"tool_calls"}]}`, step, string(body))
		}
		next := func() {
			call(toolapi.BrowserInspect, map[string]any{"cursor": pinned.Next})
		}
		if otherTool && step == 3 {
			if !strings.Contains(toolResult, "PAGE_TWO_BODY") {
				t.Error("missing observation before unrelated tool")
			}
			call("search_skills", map[string]any{})
			return
		}
		switch phase {
		case 1:
			if len(req.Tools) != 1 || len(req.Messages) == 0 {
				t.Error("missing generation contract")
				w.WriteHeader(400)
				return
			}
			system, contract = req.Messages[0].Content, string(req.Tools[0])
			call(toolapi.BrowserInspect, map[string]any{"view": "text", "selector": "#proof"})
		case 2:
			if err := json.Unmarshal(codeOutput(toolResult, "web"), &pinned); err != nil || !strings.Contains(pinned.Text, "PAGE_ONE_BODY") || pinned.Next == "" {
				t.Errorf("invalid first page: %v", err)
			}
			next()
		case 3:
			pending = toolResult
			if !otherTool && !strings.Contains(pending, "PAGE_TWO_BODY") {
				t.Error("missing current page")
			}
			w.WriteHeader(400)
			fmt.Fprintf(w, `{"error":{"type":"BadRequestError","code":400,"message":"You requested %d output tokens and your prompt contains at least 262144 input tokens for a total of at least %d tokens."}}`, req.Max, 262144+req.Max)
		case 4:
			if len(req.Tools) != 0 || !strings.Contains(req.Messages[0].Content, summaryPrompt) {
				t.Error("provider rejection did not trigger a summary first")
			}
			for _, m := range req.Messages {
				if strings.Contains(m.Content, "PAGE_TWO_BODY") {
					t.Error("unread page archived")
				}
			}
			answer("Continue the browser inspection.")
		case 5:
			if len(req.Tools) != 1 || string(req.Tools[0]) != contract || len(req.Messages) == 0 || req.Messages[0].Content != system {
				t.Error("provider system prompt or tool definition changed after compaction")
			}
			if req.Max <= 0 || toolResult != pending {
				t.Error("lost or changed the pending page or output policy")
			}
			if len(live) != 1 || live[0].Tool != "web" || live[0].Action != "more" || live[0].Cursor == "" || live[0].Cursor == pinned.Next {
				t.Errorf("lost live continuation cursor: %+v", live)
			} else {
				pinned.Next = live[0].Cursor
			}
			if otherTool {
				for _, m := range req.Messages {
					if m.Role == "tool" && strings.Contains(m.Content, `"next_cursor"`) {
						t.Error("older browser result survived the compaction boundary")
					}
				}
			}
			next()
		case 6:
			if !strings.Contains(toolResult, "PAGE_THREE_BODY") {
				t.Error("did not continue at page three")
			}
			answer("done")
		default:
			t.Error("unexpected generation")
			answer("stop")
		}
	}))
	defer provider.Close()
	conn, err := connection.New(connection.LiteLLM, provider.URL)
	if err != nil {
		t.Fatal(err)
	}
	model, err := httpclient.NewClient(conn, "")
	if err != nil {
		t.Fatal(err)
	}
	defer model.Close()
	redact := func(s string) string { return s }
	runner := Runner{Generator: model, Journal: db, Session: id, Model: "fixture", Provider: conn.ID, ProjectRoot: project, Redact: redact, Scope: policy.System, Memory: &compact.Controller{Repository: db, Session: id, Model: "fixture", Prompt: summaryPrompt, Settings: compact.Defaults(), Redact: redact}}
	wantCalls, wantSteps := 3, 6
	if otherTool {
		runner.Memory.Settings.KeepRecentTokens = 1
		wantCalls, wantSteps = 4, 7
	}
	var body strings.Builder
	pages := []string{"PAGE_ONE_BODY", "PAGE_TWO_BODY", "PAGE_THREE_BODY"}
	ex := &executor{}
	for i, marker := range pages {
		if i == 2 && otherTool {
			ex.outcomes = append(ex.outcomes, toolapi.Result{Content: json.RawMessage(`{"Content":"A separate fact."}`)})
		}
		pageSize := 8 << 10
		if i == 0 {
			pageSize = 2 << 10
		}
		text := marker + strings.Repeat("x", pageSize-len(marker))
		body.WriteString(text)
		result, _ := json.Marshal(map[string]any{"content": text, "next_cursor": fmt.Sprintf("page%d", i+1)})
		ex.outcomes = append(ex.outcomes, toolapi.Result{Content: result})
	}
	runner.Tools = inspectTools{executor: ex, otherTool: otherTool}
	if os.Getenv("MECA_TEST_NATIVE_COMPACTION") == "1" {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/html")
			fmt.Fprintf(w, "<pre id='proof'>%s%sNEVER_REQUESTED_SUFFIX</pre>", body.String(), strings.Repeat("x", 128<<10))
		}))
		defer server.Close()
		state := filepath.Join(home, ".meca")
		if _, err := nativebrowser.PrepareAndCheck(ctx, state); err != nil {
			t.Fatal(err)
		}
		browser, err := local.NewExecutor(project, home, state, redact, local.Options{})
		if err != nil {
			t.Fatal(err)
		}
		defer browser.Close()
		args, _ := json.Marshal(map[string]string{"action": "open", "url": server.URL})
		op, err := browser.Prepare(ctx, runner.Scope, toolapi.Call{ID: "open", Name: "browser_action", Arguments: args})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := op.Execute(ctx); err != nil {
			t.Fatal(err)
		}
		runner.Tools = browser
	}
	summaries, inspections := 0, 0
	result, err := runner.Run(ctx, "Read three pages", func(ev runrecord.Event) error {
		switch ev.Kind {
		case "retry":
			t.Error("budget retry event")
		case "compaction":
			summaries++
		case "tool_succeeded":
			if ev.Call != nil && ev.Call.ParentExecutionID != "" {
				inspections++
			}
		}
		return nil
	})
	if err != nil || result.Text != "done" || step != wantSteps || summaries != 1 || inspections != wantCalls {
		t.Fatalf("steps=%d summaries=%d inspections=%d err=%v", step, summaries, inspections, err)
	}
}
