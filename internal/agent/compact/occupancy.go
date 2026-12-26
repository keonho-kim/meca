// Purpose: Estimate current context pressure from the last measured text projection.
// Pattern: Two counters owned by a single execution, with no retained prompt.
// Usage: Refresh only when exact tokenization of the new request is unavailable.
// Related: internal/agent/run/request_usage.go, internal/agent/compact/controller.go.
package compact

import "github.com/keonho-kim/meca/internal/agent/model"

type Occupancy struct{ bytes, tokens int64 }

// Encoded image bytes do not predict visual tokens. Leave multimodal
// estimates to the existing provider watermark and capacity recovery.
func textOnly(messages []model.Message) bool {
	for i := range messages {
		if len(messages[i].Images) > 0 {
			return false
		}
	}
	return true
}

func (o *Occupancy) Observe(messages []model.Message, size, tokens int64) {
	*o = Occupancy{}
	if size > 0 && tokens > 0 && textOnly(messages) {
		o.bytes, o.tokens = size, tokens
	}
}

// Estimate influences compaction only. It never changes output allowances,
// usage counters, prices or token counts reported as exact measurements.
func (o Occupancy) Estimate(messages []model.Message, size int64) int64 {
	if o.bytes == 0 || size <= 0 || !textOnly(messages) {
		return 0
	}
	scaled := int64(float64(size) * float64(o.tokens) / float64(o.bytes))
	if size > o.bytes {
		scaled = max(scaled, o.tokens+EstimateBytes(size-o.bytes).Amount)
	}
	return max(1, scaled)
}
