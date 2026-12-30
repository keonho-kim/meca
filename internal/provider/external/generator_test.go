// Purpose: Verify preparation ownership, stream ordering and run isolation through a controlled host.
// Pattern: Model-adapter contract tests over the real call registry.
// Usage: go test -race ./internal/provider/external.
// Related: internal/provider/external/generator.go, internal/host/registry.go.
package external

import (
	"context"
	"encoding/json"
	"sync/atomic"
	"testing"

	"github.com/keonho-kim/meca/internal/agent/model"
	tool "github.com/keonho-kim/meca/internal/agent/tool"
	"github.com/keonho-kim/meca/internal/host"
	"github.com/keonho-kim/meca/internal/host/hosttest"
	"github.com/keonho-kim/meca/internal/provider/connection"
)

func modelHost(t *testing.T) *Generator {
	t.Helper()
	r := host.New()
	t.Cleanup(r.Close)
	_, err := r.Register(host.Registration{Protocol: host.Protocol, App: "model", Version: "v1", Models: []host.Model{{Ref: "chat", Source: "test", Info: connection.ModelInfo{ID: "model"}, Tools: true}}})
	if err != nil {
		t.Fatal(err)
	}
	selected, err := r.Selection(connection.ExternalRef{App: "model", Ref: "chat", Version: "v1"})
	if err != nil {
		t.Fatal(err)
	}
	g, err := New(r, selected)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(g.Close)
	return g
}

func TestPreparedLifetimeAndRunIsolation(t *testing.T) {
	g := modelHost(t)
	ctx := t.Context()
	var generates atomic.Int32
	hosttest.Serve(t, g.Host, g.Connection, func(e host.Envelope, reply hosttest.Reply) {
		switch e.Kind {
		case "model.prepare":
			reply("done", Prepared{Ref: e.Call, Budget: model.InputBudget{Window: 8192, InputTokens: 200}, InputSource: "estimate"})
		case "model.generate":
			generates.Add(1)
			reply("event", hosttest.EncodeEvent(model.Event{Delta: "old", Streaming: true}))
			reply("event", hosttest.EncodeEvent(model.Event{Retry: &model.Retry{Attempt: 2, MaxAttempts: 2}}))
			reply("done", hosttest.EncodeEvent(model.Event{Delta: "new", ReplaceOutput: true, Done: true}))
		}
	})
	first, releaseFirst := g.NewRunGenerator()
	second, releaseSecond := g.NewRunGenerator()
	prepareCtx, cancel := context.WithCancel(ctx)
	p, err := first.(interface {
		Prepare(context.Context, model.Request) (model.PreparedGeneration, error)
	}).Prepare(prepareCtx, model.Request{ModelID: "model"})
	if err != nil {
		t.Fatal(err)
	}
	cancel()
	if generates.Load() != 0 || p.Budget.InputTokens != 0 {
		t.Fatal("preparation generated or mislabeled an estimate")
	}
	other, err := second.(interface {
		Prepare(context.Context, model.Request) (model.PreparedGeneration, error)
	}).Prepare(ctx, model.Request{ModelID: "model"})
	if err != nil {
		t.Fatal(err)
	}
	var events []model.Event
	if err := p.Send(ctx, func(e model.Event) error { events = append(events, e); return nil }); err != nil {
		t.Fatal(err)
	}
	if len(events) != 3 || events[1].Retry == nil || !events[2].ReplaceOutput || !events[2].Done {
		t.Fatal(events)
	}
	if err := p.Send(ctx, func(model.Event) error { return nil }); err == nil {
		t.Fatal("prepared generation reused")
	}
	if err := other.Send(ctx, func(model.Event) error { return nil }); err != nil {
		t.Fatal("other run invalidated", err)
	}
	releaseFirst()
	releaseSecond()
	if generates.Load() != 2 {
		t.Fatal("unexpected generation count", generates.Load())
	}
}

func TestIncompleteCallsAreRejected(t *testing.T) {
	g := modelHost(t)
	hosttest.Serve(t, g.Host, g.Connection, func(e host.Envelope, reply hosttest.Reply) {
		switch e.Kind {
		case "model.prepare":
			reply("done", Prepared{Ref: e.Call})
		case "model.generate":
			reply("event", hosttest.EncodeEvent(model.Event{Calls: []tool.Call{{ID: "p", Name: "codemode", Arguments: json.RawMessage(`{"code":"return 1"}`)}}}))
		}
	})
	if err := g.Generate(t.Context(), model.Request{ModelID: "model"}, func(model.Event) error { t.Error("incomplete call emitted"); return nil }); err == nil {
		t.Fatal("incomplete call accepted")
	}
}

func TestRejectedPreparationReleasesModelTicket(t *testing.T) {
	for _, payload := range []string{
		`{"Ref":"ticket","Budget":{"InputTokens":-1}}`,
		`{"Ref":"ticket","Unexpected":true}`,
	} {
		t.Run(payload, func(t *testing.T) {
			g := modelHost(t)
			hosttest.RejectedPreparation(t, g.Host, g.Connection, payload, func() error {
				_, err := g.Prepare(t.Context(), model.Request{ModelID: "model"})
				return err
			})
		})
	}
}
