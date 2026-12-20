// Purpose: Report model-source coordinates separately from generated QuickJS frames.
// Pattern: Runtime diagnostic value.
// Usage: Compilation and execution return a Problem with actionable locations.
// Related: internal/tools/codemode/compile.go, internal/tools/codemode/engine.go.
package codemode

import (
	"strconv"
	"strings"
)

type Problem struct {
	GeneratedLine   int    `json:"generated_line,omitempty"`
	GeneratedColumn int    `json:"generated_column,omitempty"`
	Phase           string `json:"phase"`
	Kind            string `json:"kind"`
	Line            int    `json:"line,omitempty"`
	Column          int    `json:"column,omitempty"`
}

// VM frames refer to the transformed program. Do not forward the stack,
// which can include user-controlled text.
func (p *Problem) frame(stack string) {
	for line := range strings.SplitSeq(stack, "\n") {
		end := strings.TrimSuffix(strings.TrimSpace(line), ")")
		second := strings.LastIndexByte(end, ':')
		if second < 1 {
			continue
		}
		first := strings.LastIndexByte(end[:second], ':')
		if first < 0 {
			continue
		}
		row, err := strconv.Atoi(end[first+1 : second])
		col, err2 := strconv.Atoi(end[second+1:])
		if err == nil && err2 == nil && row > 0 && col > 0 && row <= MaxCodeBytes && col <= MaxCodeBytes {
			p.GeneratedLine, p.GeneratedColumn = row, col
			return
		}
	}
}
