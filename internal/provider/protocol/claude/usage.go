// Purpose: Merge reported cumulative Claude counters without losing unchanged cache usage.
// Pattern: Response-owned usage projection.
// Usage: Message start, message deltas and complete JSON use Decoder.setUsage.
// Related: internal/provider/protocol/claude/stream.go, internal/provider/protocol/native/state.go.
package claude

import (
	modelapi "github.com/keonho-kim/meca/internal/agent/model"
	diagcatalog "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	faults "github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/provider/protocol/native"
)

type usage struct {
	Creation struct {
		Long *int64 `json:"ephemeral_1h_input_tokens"`
	} `json:"cache_creation"`
	Input   *int64 `json:"input_tokens"`
	Output  *int64 `json:"output_tokens"`
	Created *int64 `json:"cache_creation_input_tokens"`
	Cached  *int64 `json:"cache_read_input_tokens"`
}

func (d *Decoder) setUsage(value *usage, state *native.State) error {
	if value == nil {
		return nil
	}
	for _, pair := range []struct {
		next  *int64
		saved **int64
	}{
		{value.Input, &d.usage.Input}, {value.Output, &d.usage.Output},
		{value.Created, &d.usage.Created}, {value.Cached, &d.usage.Cached},
		{value.Creation.Long, &d.usage.Creation.Long},
	} {
		if pair.next == nil {
			continue
		}
		if *pair.next < 0 || *pair.next > modelapi.MaxCallTokens {
			return faults.Errorf(diagcatalog.ClaudeInvalidClaudeTokenUsage)
		}
		*pair.saved = pair.next
	}
	if d.usage.Input == nil || d.usage.Output == nil {
		return nil
	}
	input := *d.usage.Input
	for _, counter := range []*int64{d.usage.Created, d.usage.Cached} {
		if counter != nil {
			input += *counter
		}
	}
	state.Usage = &modelapi.TokenUsage{Input: input, Output: *d.usage.Output}
	if d.usage.Cached != nil {
		state.Usage.Breakdown.MeasuredInput = state.Usage.Input
		state.Usage.CacheRead = *d.usage.Cached
	}
	if d.usage.Created != nil {
		state.Usage.CacheWrite = *d.usage.Created
	}
	if d.usage.Creation.Long != nil {
		state.Usage.LongCacheWrite = *d.usage.Creation.Long
	}
	return state.Usage.Check()
}
