// Purpose: Resolve explicit or automatic output budgets within known model capacity.
// Pattern: Pure Function.
// Usage: Inference validates configuration; providers supply effective serving limits.
// Related: internal/agent/inference/settings.go, internal/provider/httpclient/context.go.
package model

import (
	diagcatalog "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	faults "github.com/keonho-kim/meca/internal/diagnostics/fault"
)

// CheckOutputBudget accepts zero for automatic output and positive explicit limits.
func CheckOutputBudget(tokens int) error {
	if tokens < 0 || tokens > 1<<30 {
		return faults.Errorf(diagcatalog.ModelMaxOutputTokensMustBeBetweenAutomatic)
	}
	return nil
}

// OutputBudget resolves a one-off generation without previous response usage.
func OutputBudget(requested, capacity, serverOutput, input int) (int, error) {
	return Request{MaxOutput: requested}.OutputBudget(capacity, serverOutput, input)
}

// OutputBudget resolves the request's output limits against the effective context window.
func (r Request) OutputBudget(capacity, serverOutput, input int) (int, error) {
	if err := CheckOutputBudget(r.MaxOutput); err != nil {
		return 0, err
	}
	if capacity < 0 || capacity > 1<<30 || input < 0 || serverOutput < 0 {
		return 0, faults.Errorf(diagcatalog.ModelInvalidModelCapacity)
	}
	// Unknown capacity supplies no context or percentage limit. An output
	// target is independent of the server's total input window.
	if capacity == 0 {
		output := r.MaxOutput
		if output == 0 {
			output = r.AutoOutput.target()
		}
		if serverOutput > 0 {
			output = min(output, serverOutput)
		}
		return output, nil
	}
	if input >= capacity {
		return 0, &ContextLimitError{Input: input, Capacity: capacity, Tokenized: true}
	}
	limit := capacity - max(1, input)
	if serverOutput > 0 {
		limit = min(limit, serverOutput)
	}
	if r.OutputContextPercent > 0 {
		limit = min(limit, int(int64(capacity)*int64(r.OutputContextPercent)/100))
	}
	if r.MaxOutput > 0 {
		limit = min(limit, r.MaxOutput)
	} else if r.OutputContextPercent == 0 {
		limit = min(limit, r.AutoOutput.allowance(capacity, input, r.EstimatedInput))
	}
	if limit < 1 {
		return 0, faults.Errorf(diagcatalog.ModelModelContextHasNoOutputCapacity)
	}
	return limit, nil
}
