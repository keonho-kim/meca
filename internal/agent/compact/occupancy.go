// Purpose: Estimate current context pressure from the last measured projection.
// Pattern: Counters and an image identity owned by a single execution, with no retained prompt.
// Usage: Refresh only when exact tokenization of the new request is unavailable.
// Related: internal/agent/run/request_usage.go, internal/agent/compact/controller.go.
package compact

import (
	"crypto/sha256"
	"hash"

	"github.com/keonho-kim/meca/internal/agent/model"
)

type Occupancy struct {
	bytes, tokens int64
	images        [sha256.Size]byte
}

// Only compare projections with identical attachments. Hash their existing
// digests, never retain or re-encode the payload for this estimate.
func footprint(messages []model.Message, size int64) (int64, [sha256.Size]byte) {
	var key [sha256.Size]byte
	var h hash.Hash
	for i := range messages {
		if len(messages[i].Images) == 0 {
			continue
		}
		size -= int64(messages[i].ImageBytes())
		for _, img := range messages[i].Images {
			if img.Digest == "" {
				return -1, key
			}
			if h == nil {
				h = sha256.New()
			}
			h.Write([]byte(img.Digest))
		}
	}
	if h != nil {
		h.Sum(key[:0])
	}
	return size, key
}

func (o *Occupancy) Observe(messages []model.Message, size, tokens int64) {
	*o = Occupancy{}
	size, key := footprint(messages, size)
	if size > 0 && tokens > 0 {
		o.images = key
		o.bytes, o.tokens = size, tokens
	}
}

// Estimate prefers this agent's last comparable measurement. On a cold
// execution, check unusually large text before falling back to the journal.
// Opaque provider state may already contain the same calls and text.
func (c *Controller) Estimate(messages []model.Message, size int64) int64 {
	if tokens := c.Occupancy.Estimate(messages, size); tokens > 0 {
		return tokens
	}
	threshold := int64(Threshold(c.contextWindow()))
	if EstimateBytes(size).Amount < threshold {
		return 0
	}
	for i := range messages {
		m := &messages[i]
		size -= int64(m.ImageBytes() + len(m.ReasoningState) + len(m.ObservationReceipt))
	}
	if tokens := EstimateBytes(size).Amount; tokens >= threshold {
		return tokens
	}
	return 0
}

// Estimate influences compaction only. It never changes output allowances,
// usage counters, prices or token counts reported as exact measurements.
func (o Occupancy) Estimate(messages []model.Message, size int64) int64 {
	if o.bytes == 0 {
		return 0
	}
	size, key := footprint(messages, size)
	if size <= 0 || key != o.images {
		return 0
	}
	if key != [sha256.Size]byte{} {
		if size >= o.bytes {
			return o.tokens + EstimateBytes(size-o.bytes).Amount
		}
		return max(1, o.tokens-EstimateBytes(o.bytes-size).Amount)
	}
	scaled := int64(float64(size) * float64(o.tokens) / float64(o.bytes))
	if size > o.bytes {
		scaled = max(scaled, o.tokens+EstimateBytes(size-o.bytes).Amount)
	}
	return max(1, scaled)
}
