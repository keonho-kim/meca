// Purpose: Distinguish measured reasoning and priced inputs from unavailable detail.
// Pattern: Additive usage counters. Compaction is a subset of total charges.
// Usage: Each finalized attempt contributes once to ancestor totals.
// Related: internal/agent/model/cost.go, internal/storage/sqlite/usage.go.
package model

type Breakdown struct {
	SingleTokens   int64   `json:"single_tokens,omitempty"`
	TeamTokens     int64   `json:"team_tokens,omitempty"`
	SwarmTokens    int64   `json:"swarm_tokens,omitempty"`
	Reasoning      int64   `json:"reasoning,omitempty"`
	MeasuredOutput int64   `json:"measured_output,omitempty"`
	InputUSD       float64 `json:"input_usd,omitempty"`
	CacheUSD       float64 `json:"cache_usd,omitempty"`
	OutputUSD      float64 `json:"output_usd,omitempty"`
	CompactUSD     float64 `json:"compact_usd,omitempty"`
	CompactCalls   int64   `json:"compact_calls,omitempty"`
}

func (b *Breakdown) Merge(d Breakdown) {
	b.SingleTokens += d.SingleTokens
	b.TeamTokens += d.TeamTokens
	b.SwarmTokens += d.SwarmTokens
	b.Reasoning += d.Reasoning
	b.MeasuredOutput += d.MeasuredOutput
	b.InputUSD += d.InputUSD
	b.CacheUSD += d.CacheUSD
	b.OutputUSD += d.OutputUSD
	b.CompactUSD += d.CompactUSD
	b.CompactCalls += d.CompactCalls
}
