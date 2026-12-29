// Purpose: Identify literal shell output paths for scheduling and Team ownership checks.
// Pattern: Conservative scheduling hint over platform-specific literal redirects.
// Usage: ParallelBatch and prepared Team commands use these hints without narrowing workspace leases.
// Related: internal/tools/local/parallel.go, internal/tools/local/command_operation.go.
package local

import (
	"runtime"
	"strings"

	"github.com/keonho-kim/meca/internal/agent/tool"
)

func (e *Executor) redirectWave(active, calls []tool.Call, maximum int) int {
	if len(active)+len(calls) < 2 {
		return maximum
	}
	var writes map[string]bool
	check := func(call tool.Call) bool {
		if call.Name != "execute_command" {
			return true
		}
		_, in, err := e.parsedCall(call)
		if err != nil {
			return true
		}
		paths, valid := e.literalOutputs(in.Command, false)
		if !valid {
			return false
		}
		for index, path := range paths {
			if runtime.GOOS == "windows" {
				paths[index] = strings.ToUpper(path)
			}
			if writes[paths[index]] {
				return false
			}
		}
		if len(paths) > 0 && writes == nil {
			writes = map[string]bool{}
		}
		for _, path := range paths {
			writes[path] = true
		}
		return true
	}
	for _, call := range active {
		if !check(call) {
			return 0
		}
	}
	for i, call := range calls[:min(maximum, len(calls))] {
		if !check(call) {
			if len(active) == 0 && i == 0 {
				return 1
			}
			return i
		}
	}
	return maximum
}
