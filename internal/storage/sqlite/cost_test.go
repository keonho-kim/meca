// Purpose: Verify durable charges, provider estimates and aggregation across saved projects.
// Pattern: Repository contract tests.
// Usage: go test ./internal/storage/sqlite -run TestCost.
// Related: internal/storage/sqlite/usage.go, internal/agent/model/usage.go.
package sqlite

import (
	"context"
	"math"
	"testing"
	"time"

	"github.com/keonho-kim/meca/internal/agent/model"
	runrecord "github.com/keonho-kim/meca/internal/agent/record"
	"github.com/keonho-kim/meca/internal/provider/connection"
)

func TestCostRestoresReportedTotals(t *testing.T) {
	store, err := newTestStore(t)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	ctx, id := t.Context(), store.Session().ID
	for _, cost := range []*float64{nil, new(0.0), new(0.005)} {
		event := runrecord.Event{Kind: "usage", Usage: &model.TokenUsage{Input: 20, Output: 5, Cost: cost}}
		if err := store.RecordEvent(ctx, id, event); err != nil {
			t.Fatal(err)
		}
		total, err := store.TokenUsage(ctx, id)
		if err != nil || (cost == nil) != (total.Cost == nil) || cost != nil && (*total.Cost != *cost || !total.CostPartial) {
			t.Fatalf("missing, free and paid charges were conflated: %+v, %v", total, err)
		}
	}
}

func TestCostRejectsInvalidStoredAmounts(t *testing.T) {
	for _, cost := range []string{`"0.01"`, `true`, `-1`, `1e999`} {
		t.Run(cost, func(t *testing.T) {
			store, err := newTestStore(t)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() {
				if err := store.Close(); err != nil {
					t.Error(err)
				}
			})
			ctx := context.Background()
			body := `{"kind":"usage","usage":{"input":20,"output":5,"cost":` + cost + `}}`
			_, err = store.db.ExecContext(ctx, "INSERT INTO tool_events(kind,body,raw_bytes,created_at) VALUES('usage',?,?,?)", body, len(body), "2026-10-25T00:00:00Z")
			if err != nil {
				t.Fatal(err)
			}
			if _, err := store.TokenUsage(ctx, store.Session().ID); err == nil {
				t.Fatal("invalid stored charge was accepted")
			}
			var retained string
			if err := store.db.QueryRowContext(ctx, "SELECT body FROM tool_events ORDER BY sequence DESC LIMIT 1").Scan(&retained); err != nil || retained != body {
				t.Fatalf("stored record changed: %s %v", retained, err)
			}
		})
	}
}

func TestCostByModelSurvivesModelSwitch(t *testing.T) {
	store, err := newTestStore(t)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	ctx, id := t.Context(), store.Session().ID
	record := func(kind connection.ProviderKind, name string, usage model.TokenUsage) {
		t.Helper()
		price := (connection.Selection{Connection: connection.Connection{Kind: kind}, Model: name}).Pricing()
		price.Attribute(&usage)
		if err := store.RecordEvent(ctx, id, runrecord.Event{Kind: "usage", Usage: &usage}); err != nil {
			t.Fatal(err)
		}
	}
	record(connection.OpenAI, "gpt-6.1-terra", model.TokenUsage{Input: 1000, CacheRead: 400, CacheWrite: 200, Output: 66})
	record(connection.Gemini, "gemini-4-neon", model.TokenUsage{Input: 1000, Cost: new(0.0)})
	record(connection.Claude, "claude-sonnet-5-6", model.TokenUsage{Input: 1000, CacheWrite: 200, LongCacheWrite: 100, CacheRead: 200, Output: 50})
	if _, err = store.TokenUsage(ctx, id); err != nil {
		t.Fatal(err)
	}
	record(connection.OpenAI, "gpt-6.1-terra", model.TokenUsage{Input: 1000})
	total, err := store.TokenUsage(ctx, id)
	if err != nil || total.Cost == nil || math.Abs(*total.Cost-0.00437) > 1e-10 || len(total.Costs) != 3 || total.CostPartial {
		t.Fatalf("session costs %+v: %v", total, err)
	}
	for _, c := range total.Costs {
		if c.Provider == "gemini" && (c.USD != 0 || c.Estimated) {
			t.Fatal("reported zero replaced", c)
		}
		if c.Provider == "openai" && (!c.Estimated || math.Abs(c.USD-0.002) > 1e-10) {
			t.Fatal("lost model usage", c)
		}
	}
}

func TestUsageReportAcrossSavedProjects(t *testing.T) {
	ctx := t.Context()
	sessions, err := OpenSessions(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	var project, id string
	for i := 1; i <= 2; i++ {
		project = t.TempDir()
		db, err := sessions.Create(ctx, project, project)
		if err != nil {
			t.Fatal(err)
		}
		id = db.Session().ID
		u := model.TokenUsage{Input: int64(i * 100), Output: 10, Cost: new(float64(i))}
		model.Pricing{Provider: "openrouter", Model: "model"}.Attribute(&u)
		if err := db.RecordEvent(ctx, id, runrecord.Event{Kind: "usage", Usage: &u}); err != nil {
			t.Fatal(err)
		}
		cp := runrecord.Checkpoint{ID: "task", Objective: "example", Phase: "finished", Status: runrecord.Answered}
		if err := db.RecordEvent(ctx, id, runrecord.Event{Kind: "run_checkpoint", RunID: cp.ID, Checkpoint: &cp, Statistics: &runrecord.Statistics{Usage: &u}}); err != nil {
			t.Fatal(err)
		}
		if err := db.Close(); err != nil {
			t.Fatal(err)
		}
	}
	current, err := sessions.UsageReport(ctx, project, id)
	if err != nil || current.Total.Input != 200 || current.Sessions != 1 {
		t.Fatal(current, err)
	}
	all, err := sessions.UsageReport(ctx, "", "")
	if err != nil || all.Total.Input != 300 || all.Sessions != 2 || len(all.Total.Costs) != 1 || all.Total.Costs[0].USD != 3 || all.Days[13].Cost+all.Days[12].Cost != 3 {
		t.Fatal(all, err)
	}
	if err := sessions.DeleteConversation(ctx, project, id); err != nil {
		t.Fatal(err)
	}
	all, err = sessions.UsageReport(ctx, "", "")
	if err != nil || all.Sessions != 1 || all.Total.Input != 100 || all.Unavailable != 0 {
		t.Fatal(all, err)
	}
}

func TestUsageTrendsPreserveMixedRequestsAndPriceCoverage(t *testing.T) {
	db, err := newTestStore(t)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	through := time.Date(2026, time.December, 27, 0, 0, 0, 0, time.UTC)
	checkpoint := func(id string, daysAgo int, u model.TokenUsage) {
		t.Helper()
		cp := runrecord.Checkpoint{ID: id, Objective: "example", Phase: "finished", Status: runrecord.Answered}
		if err := db.RecordEvent(t.Context(), db.Session().ID, runrecord.Event{Kind: "run_checkpoint", RunID: cp.ID, Checkpoint: &cp, Statistics: &runrecord.Statistics{Usage: &u}}); err != nil {
			t.Fatal(err)
		}
		// Anchor the commit timestamp, which is separate from the event timestamp.
		if _, err := db.db.ExecContext(t.Context(), "UPDATE tool_events SET created_at=? WHERE sequence=(SELECT max(sequence) FROM tool_events)", through.AddDate(0, 0, -daysAgo).Format(time.RFC3339)); err != nil {
			t.Fatal(err)
		}
	}
	// A single root request includes its peers and workers. Joining its
	// model rows must not multiply the request-level tokens or total.
	checkpoint("mixed", 0, model.TokenUsage{Input: 40, Output: 10, Cost: new(23.), Costs: []model.ModelCost{
		{Provider: "one", Model: "a", USD: 3}, {Provider: "one", Model: "b", USD: 4, Estimated: true},
		{Provider: "two", Model: "c", USD: 5}, {Provider: "three", Model: "d", USD: 4},
		{Provider: "four", Model: "e", USD: 3}, {Provider: "five", Model: "f", USD: 2}, {Provider: "six", Model: "g", USD: 1},
	}})
	checkpoint("partial", 0, model.TokenUsage{Output: 5})
	checkpoint("free", 1, model.TokenUsage{Input: 2, Cost: new(0.)})
	checkpoint("unknown", 2, model.TokenUsage{Input: 3})
	checkpoint("old", 14, model.TokenUsage{Output: 900, Cost: new(999.)})
	report := model.UsageReport{Through: through}
	if err := db.addReport(t.Context(), &report); err != nil {
		t.Fatal(err)
	}
	finishReport(&report)
	today := report.Days[len(report.Days)-1]
	if today.Tokens != 55 || today.Cost != 23 || !today.Priced || !today.Partial || !today.Estimated {
		t.Fatal(today)
	}
	free, unknown := report.Days[len(report.Days)-2], report.Days[len(report.Days)-3]
	if !free.Priced || free.Estimated || free.Cost != 0 || free.Partial || unknown.Priced || !unknown.Partial {
		t.Fatal(free, unknown)
	}
	p := report.Providers
	if len(p) != 6 || p[0].Provider != "one" || !p[0].Estimated || p[0].Total != 7 || !p[4].Other || p[4].Total != 3 || p[5].Other || p[5].Provider != "" || p[5].Total != 1 {
		t.Fatal(p)
	}
}
