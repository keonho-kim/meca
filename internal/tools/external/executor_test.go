// Purpose: Verify canceled external effects retain their observed results and stale plans never mutate.
// Pattern: Controlled external effect boundary tests.
// Usage: go test -race ./internal/tools/external.
// Related: internal/tools/external/executor.go, internal/host/calls.go.
package external

import (
	"context"
	"encoding/json"
	"sync/atomic"
	"testing"

	tool "github.com/keonho-kim/meca/internal/agent/tool"
	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	"github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/host"
	"github.com/keonho-kim/meca/internal/host/hosttest"
	"github.com/keonho-kim/meca/internal/policy"
)

func canvasHost(t *testing.T, definition tool.Definition) *Executor {
	t.Helper()
	r := host.New()
	t.Cleanup(r.Close)
	_, err := r.Register(host.Registration{Protocol: host.Protocol, App: "app", Version: "v1", Tools: []tool.Definition{definition}})
	if err != nil {
		t.Fatal(err)
	}
	e, err := New(r, host.Context{App: "app", ToolVersion: "v1", Revision: "r1"})
	if err != nil {
		t.Fatal(err)
	}
	return e
}

func TestExternalEffectSettlement(t *testing.T) {
	for _, outcome := range []string{"cancel after change", "stale target"} {
		t.Run(outcome, func(t *testing.T) {
			e := canvasHost(t, tool.Definition{Name: "canvas", Description: "Save canvas", Effect: policy.Change})
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			var effects atomic.Int32
			hosttest.Serve(t, e.Host, e.Connection, func(event host.Envelope, reply hosttest.Reply) {
				switch event.Kind {
				case "tool.prepare":
					var p PrepareRequest
					if err := host.Decode(event.Payload, &p); err != nil {
						t.Error(err)
					}
					reply("done", Prepared{Ref: event.Call, Binding: p.Binding, Revision: "r1", Preparation: tool.Preparation{Target: "canvas:one"}})
				case "tool.execute":
					var p ExecuteRequest
					if err := host.Decode(event.Payload, &p); err != nil {
						t.Error(err)
					}
					effects.Add(1)
					result := tool.Result{Failed: true, Failure: &fault.Failure{Code: diag.StaleTarget, Detail: diag.Text(diag.HostConflict)}, Content: json.RawMessage(`{}`)}
					if outcome == "cancel after change" {
						cancel()
						result = tool.Result{Started: true, Failed: true, Content: json.RawMessage(`{"saved":true,"partial":true}`), Versions: map[string]string{"canvas:one": "r2"}}
					}
					reply("done", Executed{Ref: p.Prepared.Ref, Binding: p.Prepared.Binding, Result: hosttest.EncodeResult(result)})
				}
			})
			op, err := e.Prepare(ctx, policy.System, tool.Call{ID: "p", ExecutionID: "e", Name: "canvas", Arguments: json.RawMessage("{}")})
			if err != nil || effects.Load() != 0 {
				t.Fatal("prepare", err, effects.Load())
			}
			result, err := op.Execute(ctx)
			if err != nil || !result.Failed || effects.Load() != 1 {
				t.Fatal(result, err, effects.Load())
			}
			if outcome == "cancel after change" {
				if !result.Started || result.Versions["canvas:one"] != "r2" {
					t.Fatal(result)
				}
			} else if result.Started || result.Failure == nil || result.Failure.Code != diag.StaleTarget {
				t.Fatal(result)
			}
			if _, err := op.Execute(t.Context()); err == nil || effects.Load() != 1 {
				t.Fatal("effect replayed")
			}
		})
	}
}

func TestRejectedPreparationReleasesToolTicket(t *testing.T) {
	for _, payload := range []string{
		`{"Ref":"ticket","Binding":"wrong","Revision":"v1","Preparation":{"Target":"canvas:one"}}`,
		`{"Ref":"ticket","Unexpected":true}`,
	} {
		t.Run(payload, func(t *testing.T) {
			e := canvasHost(t, tool.Definition{Name: "canvas", Description: "Save canvas", Effect: policy.Change})
			hosttest.RejectedPreparation(t, e.Host, e.Connection, payload, func() error {
				_, err := e.Prepare(t.Context(), policy.System, tool.Call{ID: "call", Name: "canvas", Arguments: json.RawMessage(`{}`)})
				return err
			})
		})
	}
}

func TestDefinitionsDoNotExposeValidationSchema(t *testing.T) {
	e := canvasHost(t, tool.Definition{
		Name: "canvas", Description: "Read canvas", Parameters: []tool.Parameter{{Name: "items", Kind: tool.ObjectList, Max: 64, Fields: []tool.Parameter{{Name: "name", Kind: tool.Text, MaxBytes: 32, Values: []string{"one"}}}}},
	})
	first := e.Definitions()
	first[0].Name = "changed"
	first[0].Parameters[0].Name = "changed"
	first[0].Parameters[0].Fields[0].Values[0] = "changed"
	next := e.Definitions()
	if next[0].Name != "canvas" || next[0].Parameters[0].Name != "items" || next[0].Parameters[0].Fields[0].Values[0] != "one" || !e.Owns("canvas") {
		t.Fatal("model-facing definitions changed private execution contracts", next)
	}
}
