// Purpose: Identify literal shell output paths for scheduling and Team ownership checks.
// Pattern: Conservative scheduling hint over platform-specific literal redirects.
// Usage: ParallelBatch and prepared Team commands use these hints without narrowing workspace leases.
// Related: internal/tools/local/parallel.go, internal/tools/local/command_operation.go.
package local

import (
	"context"
	"github.com/keonho-kim/meca/internal/platform"

	"github.com/keonho-kim/meca/internal/agent/tool"
)

type shellOutput struct {
	Paths   []string
	Unknown bool
}

// Analyze a command wave once. A dynamic destination cannot share its wave.
func (e *Executor) redirectWave(ctx context.Context, active, calls []tool.Call, maximum int) (int, error) {
	if len(active)+len(calls) < 2 {
		return maximum, nil
	}
	size := 0
	for _, call := range calls[:min(len(calls), maximum)] {
		if call.Name != "execute_command" {
			break
		}
		size++
	}
	batch := make([]tool.Call, 0, len(active)+size)
	batch = append(batch, active...)
	batch = append(batch, calls[:size]...)
	plans, err := e.shellOutputs(ctx, batch, false)
	if err != nil {
		return 0, err
	}
	var writes []string
	for i, plan := range plans {
		conflict := plan.Unknown
		for _, path := range plan.Paths {
			for _, prior := range writes {
				if platform.Contains(prior, path) || platform.Contains(path, prior) {
					conflict = true
					break
				}
			}
			if conflict {
				break
			}
		}
		if conflict {
			if i == 0 && len(active) == 0 {
				return 1, nil
			}
			return max(0, i-len(active)), nil
		}
		writes = append(writes, plan.Paths...)
	}
	return maximum, nil
}
