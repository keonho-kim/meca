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

const summaryPercent = 7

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
		limits.OutputContextPercent = summaryPercent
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

// KeepPrefix checks whether optional maintenance can safely wait. The
// provider's maximum output is not the expected growth. Reserve the larger
// of observed growth and a recent tail bounded by a summary packet.
func (c *Controller) KeepPrefix(input int64, window int) bool {
	if window <= 0 || c.InputRate <= 0 || c.CachedInput <= 0 || c.CacheRate >= c.InputRate {
		return false
	}
	reserve := max(c.LastOutput, min(int64(c.Settings.KeepRecentTokens), int64(window)*summaryPercent/100))
	if c.LastInput > 0 {
		reserve = max(reserve, input-c.LastInput)
	}
	return input < int64(window)-reserve
}

// Compare a single reuse with the cost of a summary and rebuilding the
// retained prefix. Distinguish cached from uncached bytes being removed.
// Price the first summary conservatively until its actual size is available.
func (c *Controller) deferSummary(sourceBytes int64, b summaryBudget, in modelapi.ContextMeasurement) bool {
	removed := min(in.Input, EstimateBytes(sourceBytes).Amount)
	cached := min(in.Input, c.CachedInput)
	hits := min(cached, removed)
	saving := float64(hits)*c.CacheRate + float64(removed-hits)*c.InputRate
	summary := int64(b.outputTokens)
	if prior := EstimateBytes(int64(len(c.memory.Markdown))).Amount; prior > 0 {
		summary = min(summary, prior)
	}
	write := max(c.WriteRate, c.InputRate)
	rebuild := float64(cached-hits) * (write - c.CacheRate)
	packet := int64(b.inputBytes-b.sourceBytes) + min(sourceBytes, int64(b.sourceBytes))
	cost := rebuild + float64(EstimateBytes(packet).Amount)*c.InputRate + float64(summary)*(c.OutputRate+write)
	return saving <= cost
}
