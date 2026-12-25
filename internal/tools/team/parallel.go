// Purpose: Schedule independent reads around ordered peer updates and workspace operations.
// Pattern: Team-scoped scheduling adapter to the existing local command planner.
// Usage: The ordinary run loop discovers ParallelBatch on the team executor.
// Related: internal/tools/team/executor.go, internal/tools/local/parallel.go, internal/agent/run/batch.go.
package team

import (
	"context"

	toolapi "github.com/keonho-kim/meca/internal/agent/tool"
	"github.com/keonho-kim/meca/internal/policy"
	localcatalog "github.com/keonho-kim/meca/internal/tools/local/catalog"
	"github.com/keonho-kim/meca/internal/tools/team/catalog"
)

func (e *Executor) ParallelBatch(ctx context.Context, scope policy.Scope, active, calls []toolapi.Call, maximum int) (toolapi.BatchPlan, error) {
	if len(calls) == 0 || len(active) >= maximum {
		return toolapi.BatchPlan{PreparationConcurrency: 1}, nil
	}
	if calls[0].Name == "mcp" {
		return e.Local.ParallelBatch(ctx, scope, active, calls, maximum)
	}
	if calls[0].Name != "execute_command" {
		if len(active) != 0 {
			return toolapi.BatchPlan{PreparationConcurrency: 1}, nil
		}
		// Peer mutations publish to one ordered log. Reads do not depend
		// on that log, so they can overlap one publication in either order.
		routed, _ := e.Local.(interface{ ExternalTool(string) bool })
		publication := false
		n := 0
		for _, call := range calls[:min(len(calls), maximum)] {
			if routed != nil && routed.ExternalTool(call.Name) {
				break
			}
			if !localcatalog.ParallelRead(call.Name) {
				if publication || !catalog.IsTool(call.Name) || call.Name == "wait" {
					break
				}
				publication = true
			}
			n++
		}
		return toolapi.BatchPlan{Count: max(n, 1), PreparationConcurrency: 1}, nil
	}
	end := 0
	for end < len(calls) && calls[end].Name == "execute_command" {
		end++
	}
	for _, call := range active {
		if call.Name != "execute_command" {
			return toolapi.BatchPlan{PreparationConcurrency: 1}, nil
		}
	}
	return e.Local.ParallelBatch(ctx, scope, active, calls[:end], maximum)
}
