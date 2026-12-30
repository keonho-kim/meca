// Purpose: Verify browser commands, revision-bound editing and submission lookup use the native contract.
// Pattern: Application adapter integration tests.
// Usage: go test ./internal/serverapi -run TestApplication.
// Related: internal/serverapi/application.go, internal/serverapi/skills.go.
package serverapi

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/keonho-kim/meca/internal/agent/media"
	"github.com/keonho-kim/meca/internal/agent/model"
	"github.com/keonho-kim/meca/internal/agent/modeltest"
	v1 "github.com/keonho-kim/meca/internal/serverapi/gen/mecav1"
)

func TestApplicationCommandsAndEditor(t *testing.T) {
	f := newFixture(t, nil)
	transport := nativeTransport(t, f, "sse")
	catalog := nativeCommand(t, transport, &v1.Command{Operation: &v1.Command_CommandCatalog{CommandCatalog: &v1.Empty{}}}).GetCommandCatalog()
	if !slices.ContainsFunc(catalog.GetItems(), func(item *v1.CommandDescription) bool { return item.Name == "!mcp" }) {
		t.Fatal(catalog)
	}
	for _, text := range []string{"!new", "!quit", ":q"} {
		reply := nativeCommand(t, transport, &v1.Command{Operation: &v1.Command_ParseInput{ParseInput: &v1.ParseInput{Text: text}}})
		if reply.GetError().GetCode() != "invalid_argument" {
			t.Fatal(text, reply)
		}
	}
	parsed := nativeCommand(t, transport, &v1.Command{Operation: &v1.Command_ParseInput{ParseInput: &v1.ParseInput{Text: `!dir "folder with spaces"`}}}).GetParsedInput()
	if parsed.GetAction() != "dir" || parsed.GetArgument() != "folder with spaces" {
		t.Fatal(parsed)
	}
	path := filepath.Join(f.project, "edit.txt")
	if err := os.WriteFile(path, []byte("initial\n"), 0600); err != nil {
		t.Fatal(err)
	}
	doc := nativeCommand(t, transport, &v1.Command{Operation: &v1.Command_EditorRead{EditorRead: &v1.EditFile{Path: "edit.txt"}}}).GetEditor()
	if !doc.GetEditable() || doc.GetText() != "initial\n" || doc.GetRevision() == "" {
		t.Fatal(doc)
	}
	save := nativeCommand(t, transport, &v1.Command{Operation: &v1.Command_EditorSave{EditorSave: &v1.EditFile{Path: "edit.txt", Text: "updated\n", Revision: doc.Revision}}})
	if save.GetEditor().GetRevision() == doc.Revision || save.GetEditor().GetText() != "" {
		t.Fatal(save)
	}
	conflict := nativeCommand(t, transport, &v1.Command{Operation: &v1.Command_EditorSave{EditorSave: &v1.EditFile{Path: "edit.txt", Text: "stale", Revision: doc.Revision}}})
	if conflict.GetError().GetCode() != "conflict" {
		t.Fatal(conflict)
	}
	wrong := nativeCommand(t, transport, &v1.Command{WorkspaceId: "unknown", Operation: &v1.Command_Capabilities{Capabilities: &v1.Empty{}}})
	if wrong.GetError().GetCode() != "not_found" {
		t.Fatal("workspace silently fell back", wrong)
	}
}

func TestApplicationLookupNeverRepeatsGeneration(t *testing.T) {
	var calls atomic.Int32
	f := newFixture(t, modeltest.Generator(func(_ context.Context, _ model.Request, emit func(model.Event) error) error {
		calls.Add(1)
		return emit(model.Event{Delta: "done", Done: true, Usage: &model.TokenUsage{Input: 7, Output: 5}})
	}))
	task, cursor := startNativeTask(t, f, "lookup-original-key", "one request")
	waitNativeTask(t, deadline(t), f.app, task.ID, cursor)
	batch, err := f.app.Replay(cursor)
	if err != nil {
		t.Fatal(err)
	}
	measured := false
	for _, event := range batch.Events {
		if event.Task == task.ID && event.Record.Kind == "request_finished" {
			measured = event.Record.Statistics != nil && event.Record.Statistics.Usage != nil && event.Record.Statistics.Usage.Output == 5
		}
	}
	if !measured {
		t.Fatal("terminal stream lost final usage statistics")
	}
	second, err := f.app.Start(deadline(t), task.Session, "lookup-second-key", "second request")
	if err != nil {
		t.Fatal(err)
	}
	waitNativeTask(t, deadline(t), f.app, second.ID, cursor)
	transport := nativeTransport(t, f, "sse")
	for range 3 {
		reply := nativeCommand(t, transport, &v1.Command{Operation: &v1.Command_LookupRequest{LookupRequest: &v1.RequestLookup{SessionId: task.Session, Key: "lookup-original-key"}}})
		if reply.GetTask().GetId() != task.ID {
			t.Fatal(reply)
		}
		if reply.GetTask().GetOutcome() != "completed" {
			t.Fatal("lost a retained successful outcome", reply)
		}
	}
	if calls.Load() != 2 {
		t.Fatal("lookup repeated generation", calls.Load())
	}
}

func TestApplicationUsageTrends(t *testing.T) {
	a := API{UsageReport: func(context.Context, string, string) (model.UsageReport, error) {
		report := model.UsageReport{Through: time.Date(2026, 12, 27, 0, 0, 0, 0, time.UTC), Sessions: 2}
		report.Days[0] = model.UsageDay{Priced: true}
		report.Days[1] = model.UsageDay{Tokens: 7, Partial: true}
		report.Days[2] = model.UsageDay{Priced: true, Cost: 1.5, Estimated: true}
		report.Providers = []model.ProviderTrend{{Provider: "sample", USD: [model.UsageDays]float64{2: 1.5}}}
		return report, nil
	}}
	reply, err := a.applicationCall(t.Context(), &v1.Command{Operation: &v1.Command_AllUsage{AllUsage: &v1.Empty{}}})
	trend := reply.GetUsage().GetTrends()
	if err != nil || reply.GetUsage().GetSessions() != 2 || len(trend.GetDays()) != model.UsageDays || len(trend.GetProviders()) != 1 {
		t.Fatal(reply, err)
	}
	if trend.Days[0].Date != "2026-12-14" || trend.Days[0].Cost == nil || trend.Days[1].Cost != nil || !trend.Days[1].Partial || trend.Days[1].Tokens != 7 || !trend.Days[2].Estimated || trend.Providers[0].Usd[2] != 1.5 {
		t.Fatal(trend)
	}
}

func TestApplicationSessionRequestPreviews(t *testing.T) {
	f := newFixture(t, idleGenerator)
	ctx := t.Context()
	image, err := media.New("private.png", "image/png", "png", 1, 1, []byte("pixels"))
	if err != nil {
		t.Fatal(err)
	}
	for _, latest := range []model.Message{
		{Role: "user", Content: strings.Repeat("x", 75) + testToken},
		{Role: "user", Content: "Review\nlatest draft", Images: []media.Image{image}},
	} {
		state, err := f.app.Select(ctx, "", true)
		if err != nil {
			t.Fatal(err)
		}
		for _, message := range []model.Message{{Role: "user", Content: "title"}, latest, {Role: "assistant", Content: "answer"}} {
			if err := f.store.AppendMessage(ctx, state.Session.ID, message); err != nil {
				t.Fatal(err)
			}
		}
	}
	wire := nativeTransport(t, f, "sse")
	list := func(cursor string, preview bool) *v1.Sessions {
		t.Helper()
		page := nativeCommand(t, wire, &v1.Command{Operation: &v1.Command_ListSessions{ListSessions: &v1.SessionListRequest{Cursor: cursor, Limit: 1, IncludeRequest: preview}}}).GetSessions()
		if len(page.GetItems()) != 1 || page.Items[0].Summary != "title" {
			t.Fatal(page)
		}
		return page
	}
	first := list("", true)
	if row := first.Items[0]; first.NextCursor == "" || row.LastRequest != "Review latest draft" || !row.RequestImage {
		t.Fatal(first)
	}
	if row := list(first.NextCursor, true).Items[0]; row.LastRequest != strings.Repeat("x", 75)+"[redacted]" || row.RequestImage {
		t.Fatal(row)
	}
	if row := list("", false).Items[0]; row.LastRequest != "" || row.RequestImage {
		t.Fatal("metadata-only list exposed a preview")
	}
}
