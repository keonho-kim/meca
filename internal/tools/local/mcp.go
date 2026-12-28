// Purpose: Expose only enabled MCP capabilities to model code.
// Pattern: Prepared tool operation.
// Usage: Executor.prepare dispatches a validated mcp call.
// Related: internal/mcp/runtime.go, internal/tools/local/catalog/catalog.go.
package local

import (
	"context"

	tool "github.com/keonho-kim/meca/internal/agent/tool"
	"github.com/keonho-kim/meca/internal/mcp"
	"github.com/keonho-kim/meca/internal/policy"
	"github.com/keonho-kim/meca/internal/tools/mcptool"
	"github.com/keonho-kim/meca/internal/tools/workspacegate"
)

type mcpOperation struct {
	operation
	server mcp.Server
}

func (op *mcpOperation) Execute(ctx context.Context) (tool.Result, error) {
	if err := op.claim(ctx); err != nil {
		return tool.Result{}, err
	}
	if op.spec.Effect == policy.Change {
		var group string
		if op.executor.mcp.Parallel(op.server, op.input.Action, op.input.Params) {
			group = op.server.Revision
		}
		release, err := workspacegate.AcquireShared(ctx, group)
		if err != nil {
			return tool.Result{}, err
		}
		defer release()
		if err := op.mutable(); err != nil {
			return tool.Result{}, err
		}
	}
	return mcptool.Execute(ctx, op.executor.mcp, op.input.Action, op.server, op.input.Params, op.input.Fresh)
}

// Admit independent reads together. Calls that require broad workspace
// protection may share that reservation only for the same registration.
func (e *Executor) planMCP(active, calls []tool.Call, maximum int) tool.BatchPlan {
	plan := tool.BatchPlan{PreparationConcurrency: 1}
	var cohort string
	n := 0
	admit := func(call tool.Call) bool {
		if call.Name != "mcp" || n >= min(mcp.MaxParallel, maximum) {
			return false
		}
		_, input, err := e.parsedCall(call)
		if err != nil {
			return false
		}
		server, workspaceFree, err := mcptool.Bind(e.mcp, input.Action, input.Server)
		if err != nil {
			return false
		}
		if !workspaceFree {
			if !e.mcp.Parallel(server, input.Action, input.Params) || cohort != "" && cohort != server.Revision {
				return false
			}
			cohort = server.Revision
		}
		n++
		return true
	}
	for _, call := range active {
		if !admit(call) {
			return plan
		}
	}
	for _, call := range calls {
		if !admit(call) {
			break
		}
		plan.Count++
	}
	if len(active) == 0 && plan.Count == 0 {
		plan.Count = 1
	}
	return plan
}
