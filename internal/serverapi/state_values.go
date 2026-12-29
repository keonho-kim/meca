// Purpose: Convert runtime time and usage values into public state fields.
// Pattern: Pure wire projection.
// Usage: Snapshot execution entries use these shared conversions.
// Related: internal/serverapi/projection.go, api/meca/v1/state.proto.
package serverapi

import (
	"time"

	"github.com/keonho-kim/meca/internal/agent/model"
	"github.com/keonho-kim/meca/internal/agent/record"
	v1 "github.com/keonho-kim/meca/internal/serverapi/gen/mecav1"
)

func wireTime(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.UTC().Format(time.RFC3339Nano)
}

func wireUsage(u *model.TokenUsage) *v1.Usage {
	if u == nil {
		return nil
	}
	out := &v1.Usage{
		InferenceCalls: u.Breakdown.InferenceCalls,
		InferenceUsd:   u.Breakdown.InferenceUSD,
		ChildCalls:     u.Breakdown.ChildCalls,
		ChildUsd:       u.Breakdown.ChildUSD,
		RetryCalls:     u.Breakdown.RetryCalls,
		RetryUsd:       u.Breakdown.RetryUSD,
		SingleTokens:   u.Breakdown.SingleTokens, TeamTokens: u.Breakdown.TeamTokens, SwarmTokens: u.Breakdown.SwarmTokens,
		Reasoning: u.Breakdown.Reasoning, MeasuredInput: u.Breakdown.MeasuredInput, MeasuredOutput: u.Breakdown.MeasuredOutput, InputUsd: u.Breakdown.InputUSD, CacheUsd: u.Breakdown.CacheUSD, OutputUsd: u.Breakdown.OutputUSD, CompactUsd: u.Breakdown.CompactUSD, CompactCalls: u.Breakdown.CompactCalls, SessionTps: u.SessionTPS(), CacheRead: u.CacheRead, CacheWrite: u.CacheWrite, Input: u.Input, Output: u.Output, Cost: u.Cost, CostPartial: u.CostPartial}
	for _, cost := range u.Costs {
		out.Costs = append(out.Costs, &v1.ModelCost{Provider: cost.Provider, Model: cost.Model, Usd: cost.USD, Estimated: cost.Estimated})
	}
	return out
}

func wireStatistics(s record.Statistics) *v1.Statistics {
	var last *v1.ContextUsage
	if c := s.LastContext; c != nil {
		last = &v1.ContextUsage{Input: c.Input, Window: int64(c.Window), CompactThreshold: int64(c.CompactThreshold), Source: c.Source}
	}
	return &v1.Statistics{LastContext: last, ReceivedBytes: s.ReceivedBytes, ModelWaitMillis: s.ModelWaitMillis, PreparationMillis: s.PreparationMillis, Concurrent: s.Concurrent, ElapsedMillis: s.ElapsedMillis, GenerationMillis: s.GenerationMillis,
		CodeExecutions: s.CodeExecutions, ToolExecutions: s.ToolExecutions, ActiveMillis: s.ActiveMillis,
		Tps: s.TPS, ThroughputTps: s.ThroughputTPS, AverageTps: s.AverageTPS, ActiveCalls: int32(s.ActiveCalls), PendingUsage: int32(s.PendingUsage), FirstOutputMillis: s.FirstOutputMillis, Usage: wireUsage(s.Usage), SessionUsage: wireUsage(s.SessionUsage)}
}

// wireUsageReport adds trends only to explicit dashboard reads. The live
// statistics and compact sessionUsage paths never carry chart data.
func wireUsageReport(report *model.UsageReport) *v1.Usage {
	total := wireUsage(&report.Total)
	total.Sessions, total.UnavailableSessions = uint32(report.Sessions), uint32(report.Unavailable)
	trends := &v1.UsageTrends{Days: make([]*v1.UsageDay, len(report.Days)), Providers: make([]*v1.ProviderTrend, len(report.Providers))}
	for i, day := range report.Days {
		date := report.Through.UTC().AddDate(0, 0, i+1-len(report.Days)).Format(time.DateOnly)
		value := &v1.UsageDay{Date: date, Tokens: day.Tokens, Partial: day.Partial, Estimated: day.Estimated}
		if day.Priced {
			value.Cost = &report.Days[i].Cost
		}
		trends.Days[i] = value
	}
	for i := range report.Providers {
		p := &report.Providers[i]
		trends.Providers[i] = &v1.ProviderTrend{Provider: p.Provider, Other: p.Other, Estimated: p.Estimated, Usd: p.USD[:]}
	}
	total.Trends = trends
	return total
}
