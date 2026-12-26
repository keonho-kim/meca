// Purpose: Represent and aggregate reported tokens, charges and identified estimates.
// Pattern: Simple Module.
// Usage: Provider events, agent accounting and terminal snapshots share TokenUsage.
// Related: internal/provider/protocol/chunk.go, internal/agent/run/usage.go.
package model

import (
	"math"
	"slices"

	diagcatalog "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	faults "github.com/keonho-kim/meca/internal/diagnostics/fault"
)

const MaxCallTokens int64 = 1 << 40

type TokenUsage struct {
	Breakdown      Breakdown   `json:"breakdown,omitzero"`
	Costs          []ModelCost `json:"costs,omitempty"`
	LongCacheWrite int64       `json:"-"`
	// Session-only timing comes from settled root checkpoints, never from wire counts.
	TimedOutput int64    `json:"-"`
	TimedMillis int64    `json:"-"`
	CacheRead   int64    `json:"cache_read,omitempty"`
	CacheWrite  int64    `json:"cache_write,omitempty"`
	Input       int64    `json:"input"`
	Output      int64    `json:"output"`
	CostPartial bool     `json:"cost_partial,omitempty"`
	Cost        *float64 `json:"cost,omitempty"`
}

func (u TokenUsage) SessionTPS() *float64 {
	if u.TimedMillis <= 0 {
		return nil
	}
	return new(float64(u.TimedOutput) * 1000 / float64(u.TimedMillis))
}

// Equal compares received values, preserving absent cost versus reported zero.
func (u TokenUsage) Equal(other TokenUsage) bool {
	return u.Breakdown == other.Breakdown && slices.Equal(u.Costs, other.Costs) && u.LongCacheWrite == other.LongCacheWrite && u.CostPartial == other.CostPartial && u.CacheRead == other.CacheRead && u.CacheWrite == other.CacheWrite && u.Input == other.Input && u.Output == other.Output &&
		(u.Cost == nil && other.Cost == nil || u.Cost != nil && other.Cost != nil && *u.Cost == *other.Cost)
}

func (u TokenUsage) Check() error {
	if err := u.CheckTotals(); err != nil {
		return err
	}
	if len(u.Costs) > 1 || u.LongCacheWrite < 0 || u.LongCacheWrite > u.CacheWrite || u.CostPartial || u.Input > MaxCallTokens || u.Output > MaxCallTokens {
		return faults.Errorf(diagcatalog.ModelInvalidPerCallTokenUsage)
	}
	return nil
}

// CheckTotals validates accumulated measurements without applying per-call token bounds.
func (u TokenUsage) CheckTotals() error {
	if u.Breakdown.MeasuredInput < 0 || u.Breakdown.MeasuredInput > u.Input || u.Breakdown.Reasoning < 0 || u.Breakdown.Reasoning > u.Breakdown.MeasuredOutput || u.Breakdown.MeasuredOutput > u.Output || u.Input < 0 || u.Output < 0 || u.CacheRead < 0 || u.CacheWrite < 0 || u.CacheRead > u.Input || u.CacheWrite > u.Input-u.CacheRead {
		return faults.Errorf(diagcatalog.ModelInvalidTokenUsage)
	}
	if u.Cost != nil && (*u.Cost < 0 || math.IsNaN(*u.Cost) || math.IsInf(*u.Cost, 0)) {
		return faults.Errorf(diagcatalog.ModelInvalidProviderReportedCost)
	}
	return u.checkCosts()
}

// Clone detaches the optional charge from a producer's mutable snapshot.
func (u TokenUsage) Clone() TokenUsage {
	u.Costs = slices.Clone(u.Costs)
	if u.Cost != nil {
		u.Cost = new(*u.Cost)
	}
	return u
}

// Add combines snapshots while keeping missing cost distinct from a reported zero.
func (u TokenUsage) Add(other TokenUsage) TokenUsage {
	u.mergeCounts(other)
	u.Costs = MergeCosts(u.Costs, other.Costs)
	if other.Cost != nil || u.Cost != nil {
		var cost float64
		if u.Cost != nil {
			cost = *u.Cost
		}
		if other.Cost != nil {
			cost += *other.Cost
		}
		u.Cost = new(cost)
	}
	return u
}

// Accumulate appends into a private accumulator. The receiver must be
// newly allocated or cloned, never an already published snapshot.
func (u *TokenUsage) Accumulate(other TokenUsage) {
	u.mergeCounts(other)
	u.Costs = mergeRows(u.Costs, other.Costs)
	if other.Cost != nil {
		if u.Cost == nil {
			u.Cost = new(float64)
		}
		*u.Cost += *other.Cost
	}
}
func (u *TokenUsage) mergeCounts(other TokenUsage) {
	u.CostPartial = u.CostPartial || other.CostPartial ||
		(u.Cost != nil && other.Cost == nil && (other.Input > 0 || other.Output > 0)) ||
		(other.Cost != nil && u.Cost == nil && (u.Input > 0 || u.Output > 0))
	u.Breakdown.Merge(other.Breakdown)
	u.CacheRead += other.CacheRead
	u.CacheWrite += other.CacheWrite
	u.TimedOutput += other.TimedOutput
	u.TimedMillis += other.TimedMillis
	u.Input += other.Input
	u.Output += other.Output

}
