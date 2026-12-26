// Purpose: Reserve summary output and fixed instructions before selecting older conversation sources.
// Pattern: Pure context-budget calculation.
// Usage: Controller uses one budget for source selection and the final summary request.
// Related: internal/agent/compact/controller.go, internal/agent/compact/summarize.go, internal/agent/model/output.go.
package compact

import (
	"github.com/keonho-kim/meca/internal/agent/inference"
	modelapi "github.com/keonho-kim/meca/internal/agent/model"
	diagcatalog "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	faults "github.com/keonho-kim/meca/internal/diagnostics/fault"
)

type summaryBudget struct {
	inputBytes, sourceBytes, outputTokens int
	outputContextPercent                  uint8
}

func (c *Controller) contextWindow() int {
	if c.ContextWindow == 0 {
		return 262144
	}
	return c.ContextWindow
}

func (c *Controller) budget(previous string) (summaryBudget, error) {
	parameters, err := inference.Resolve(c.Inference, inference.Compaction)
	if err != nil {
		return summaryBudget{}, err
	}
	window := c.contextWindow()
	limits := modelapi.Request{MaxOutput: parameters.MaxOutputTokens}
	if limits.MaxOutput == 0 {
		limits.OutputContextPercent = 7
	}
	output, err := limits.OutputBudget(window, 0, 0)
	if err != nil {
		return summaryBudget{}, err
	}
	// Use a conservative byte budget for unknown tokenizers. The three-byte
	// history estimate is unsafe for dense data and cannot size a wire request.
	input := min(c.Settings.MaxInputBytes, window-output)
	base, err := c.summaryMessages(previous, nil, 0)
	if err != nil {
		return summaryBudget{}, err
	}
	// Allow room for chat framing and changes to the source envelope/count.
	remaining := input - 256
	for _, message := range base {
		remaining -= len(message.Content)
	}
	if remaining <= 0 {
		return summaryBudget{}, faults.Errorf(diagcatalog.CompactCompactionInstructionsCurrentRequestAndPreviousMemory, input, window, output)
	}
	return summaryBudget{inputBytes: input, sourceBytes: remaining, outputTokens: output, outputContextPercent: limits.OutputContextPercent}, nil
}

func (b summaryBudget) fitObserved(packetBytes int, capacity *modelapi.ContextLimitError) (summaryBudget, error) {
	limits := modelapi.Request{MaxOutput: b.outputTokens, OutputContextPercent: b.outputContextPercent}
	output, err := limits.OutputBudget(capacity.Capacity, 0, 0)
	if err != nil {
		return summaryBudget{}, err
	}
	// Actual input occupancy provides a packet-specific ratio. Leave extra
	// room for template framing and changed source selection density.
	available := capacity.Capacity - output
	input := min(b.inputBytes-1, int(int64(packetBytes)*int64(available)/int64(capacity.Input)*9/10)-256)
	remaining := b.sourceBytes - (b.inputBytes - input)
	if remaining <= 0 {
		return summaryBudget{}, faults.Errorf(diagcatalog.CompactCompactionFixedInputCannotFitTheMeasured)
	}
	b.inputBytes, b.sourceBytes, b.outputTokens = input, remaining, output
	return b, nil
}

// Defer only optional compression. If the current headroom can absorb another
// packet and rebuilding a cached prefix would cost more than removing it,
// wait for more recoverable work. Provider capacity failures always take priority.
func (c *Controller) deferSummary(sourceBytes int64, b summaryBudget, in modelapi.ContextMeasurement) bool {
	estimated := min(in.Input, EstimateBytes(sourceBytes).Amount)
	if estimated == 0 {
		return true
	}
	if c.InputRate <= 0 || c.CachedInput <= 0 || c.CacheRate >= c.InputRate {
		return false
	}
	// Compare one cached reuse with the marginal summary and prefix cost.
	// The removable part does not need to be written back after compression.
	cached := min(in.Input, c.CachedInput)
	retained := max(int64(0), cached-estimated)
	rebuild := float64(retained) * (max(c.WriteRate, c.InputRate) - c.CacheRate)
	summary := float64(min(int64(b.outputTokens), EstimateBytes(int64(len(c.memory.Markdown))).Amount))
	// The source is priced as uncached input unless the provider says otherwise.
	source := float64(min(estimated, EstimateBytes(int64(b.sourceBytes)).Amount))
	cost := rebuild + source*c.InputRate + summary*c.OutputRate
	// Even a full subsequent uncached replay could not pay for this pass.
	return float64(estimated)*c.InputRate <= cost
}
