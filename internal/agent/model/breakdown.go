// Purpose: Distinguish measured reasoning and priced inputs from unavailable detail.
// Pattern: Additive usage counters. Compaction is a subset of total charges.
// Usage: Each finalized attempt contributes once to ancestor totals.
// Related: internal/agent/model/cost.go, internal/storage/sqlite/usage.go.
package model

type Breakdown struct {
	InferenceCalls int64   `json:"inference_calls,omitempty"`
	InferenceUSD   float64 `json:"inference_usd,omitempty"`
	ChildCalls     int64   `json:"child_calls,omitempty"`
	ChildUSD       float64 `json:"child_usd,omitempty"`
	RetryCalls     int64   `json:"retry_calls,omitempty"`
	RetryUSD       float64 `json:"retry_usd,omitempty"`

	SingleTokens   int64   `json:"single_tokens,omitempty"`
	TeamTokens     int64   `json:"team_tokens,omitempty"`
	SwarmTokens    int64   `json:"swarm_tokens,omitempty"`
	Reasoning      int64   `json:"reasoning,omitempty"`
	MeasuredInput  int64   `json:"measured_input,omitempty"`
	MeasuredOutput int64   `json:"measured_output,omitempty"`
	InputUSD       float64 `json:"input_usd,omitempty"`
	CacheUSD       float64 `json:"cache_usd,omitempty"`
	OutputUSD      float64 `json:"output_usd,omitempty"`
	CompactUSD     float64 `json:"compact_usd,omitempty"`
	CompactCalls   int64   `json:"compact_calls,omitempty"`
}

func (b *Breakdown) Merge(d Breakdown) {
	b.InferenceCalls += d.InferenceCalls
	b.InferenceUSD += d.InferenceUSD
	b.ChildCalls += d.ChildCalls
	b.ChildUSD += d.ChildUSD
	b.RetryCalls += d.RetryCalls
	b.RetryUSD += d.RetryUSD
	b.SingleTokens += d.SingleTokens
	b.TeamTokens += d.TeamTokens
	b.SwarmTokens += d.SwarmTokens
	b.Reasoning += d.Reasoning
	b.MeasuredInput += d.MeasuredInput
	b.MeasuredOutput += d.MeasuredOutput
	b.InputUSD += d.InputUSD
	b.CacheUSD += d.CacheUSD
	b.OutputUSD += d.OutputUSD
	b.CompactUSD += d.CompactUSD
	b.CompactCalls += d.CompactCalls
}
