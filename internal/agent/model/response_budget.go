// Purpose: Adapt automatic generation space from one participant's completed responses.
// Pattern: Execution-local high-water mark with gradual decay.
// Usage: The decision loop copies this state into a request before provider preparation.
// Related: internal/agent/model/output.go, internal/agent/run/decision_recovery.go.
package model

// A first response has no usage history. Keep room for reasoning and a
// complete tool call even after a sequence of very short observations.
const initialOutput = 16 << 10

type ResponseBudget struct {
	Target int
	// A serving limit learned from a rejected request can only lower the window.
	Window int
	// Only the recovery attempt needs to override automatic provider sizing.
	Refitting bool
}

func (b ResponseBudget) target() int {
	if b.Target > 0 {
		return b.Target
	}
	return initialOutput
}

// Observe grows immediately with demand, but lets isolated peaks decay.
// Output already includes reasoning. Missing usage provides no signal.
func (b *ResponseBudget) Observe(output int64) {
	b.Refitting = false
	if output <= 0 {
		return
	}
	target := b.target()
	b.Target = max(initialOutput/2, target-target/4, 2*int(min(output, 1<<29)))
}

func (b ResponseBudget) allowance(window, exact int, estimate int64) int {
	target := b.target()
	if exact > 0 {
		return target
	}
	// Estimates guide headroom without proving exhaustion. A noisy projection
	// must not collapse a response to a handful of tokens.
	room := window / 2
	if estimate > 0 {
		room = max(min(room, initialOutput/2), window-int(min(estimate, int64(window))))
	}
	return min(target, room)
}

// Refit remembers a confirmed capacity even if the input itself must shrink.
// Only exact input can justify retrying with a smaller output allowance.
func (b *ResponseBudget) Refit(e *ContextLimitError, window int) bool {
	if e.Partial || e.Capacity <= 0 {
		return false
	}
	if b.Window == 0 || e.Capacity < b.Window {
		b.Window = e.Capacity
	}
	if window > 0 {
		b.Window = min(b.Window, window)
	}
	remaining := b.Window - e.Input
	if e.Input <= 0 || remaining <= 0 || remaining >= e.RequestedOutput {
		return false
	}
	b.Target = min(b.target(), remaining)
	b.Refitting = true
	return true
}
