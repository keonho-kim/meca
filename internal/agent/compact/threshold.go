// Purpose: Select an agent's compaction boundary from its serving window and next response.
// Pattern: Shared, allocation-free preflight policy.
// Usage: The controller and generation diagnostics use the same prepared budget.
// Related: internal/agent/compact/controller.go, internal/agent/run/attempt_metrics.go.
package compact

import "github.com/keonho-kim/meca/internal/agent/model"

// Threshold interpolates token counts, not percentages. Increasing the window
// must never cause an earlier summary. Large windows retain the 40% policy.
func Threshold(window int) int {
	if window <= 0 {
		return 0
	}
	x, y := 0, 0
	for _, anchor := range [...]struct{ window, percent int }{
		{128 << 10, 85}, {256 << 10, 80}, {512 << 10, 75}, {1_000_000, 40},
	} {
		if window <= anchor.window {
			width := anchor.window - x
			// Keep hundredths of a token until the final upward rounding.
			rise := anchor.window*anchor.percent - y
			return (y*width + (window-x)*rise + 100*width - 1) / (100 * width)
		}
		x, y = anchor.window, anchor.window*anchor.percent
	}
	return (window*2 + 4) / 5
}

// Trigger reserves output plus 2% for unmeasured input. On small models
// an initial output target must not consume more than half the window.
func Trigger(b model.InputBudget) int {
	reserve := b.OutputTokens
	if b.InputTokens == 0 {
		reserve += (b.Window + 49) / 50
	}
	return min(Threshold(b.Window), b.Window-min(reserve, b.Window/2))
}
