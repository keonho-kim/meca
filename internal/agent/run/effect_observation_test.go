// Purpose: Preserve observed external non-starts while retaining conservative handling of uncertain changes.
// Pattern: Engine result-recording contract regression.
// Usage: go test ./internal/agent/run -run TestObservedEffectStart.
// Related: internal/agent/tool/execution.go, internal/agent/run/execution_result.go.
package run

import (
	"context"
	"encoding/json"
	"testing"

	tool "github.com/keonho-kim/meca/internal/agent/tool"
	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	"github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/policy"
)

type observedTools struct {
	executor
	known bool
}

func (e *observedTools) Prepare(context.Context, policy.Scope, tool.Call) (tool.Execution, error) {
	return observedOperation{known: e.known}, nil
}

type observedOperation struct{ known bool }

func (observedOperation) Preparation() tool.Preparation {
	return tool.Preparation{Target: "canvas:one"}
}
func (o observedOperation) Execute(context.Context) (tool.Result, error) {
	return tool.Result{Started: false, StartedKnown: o.known, Failed: true, Content: json.RawMessage(`{"denied":true}`), Failure: &fault.Failure{Code: diag.PermissionDenied, Detail: diag.Text(diag.HostUnavailable)}}, nil
}

func TestObservedEffectStart(t *testing.T) {
	for _, known := range []bool{true, false} {
		t.Run(map[bool]string{true: "observed-not-started", false: "uncertain"}[known], func(t *testing.T) {
			g := &generator{replies: []string{codeCall(`return await tools.io({action:"write",path:"canvas",content:"save"});`), "The app did not permit the write."}}
			j := &journal{}
			r := fixture(g, &executor{}, j)
			r.Tools = &observedTools{known: known}
			if _, err := r.Run(t.Context(), "Write to the app", emit); err == nil || fault.Code(err) != diag.PermissionDenied {
				t.Fatal(err)
			}
			found := false
			for _, event := range j.events {
				if event.Operation != nil && event.Operation.Name == "write_file" {
					found = true
					if event.Operation.Started == known {
						t.Fatal("observed effect state was overwritten", event.Operation)
					}
				}
			}
			if !found {
				t.Fatal("missing durable operation result")
			}
		})
	}
}
