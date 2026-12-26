// Purpose: Attribute per-call USD amounts and combine model totals without repricing history.
// Pattern: Immutable value projection.
// Usage: Request setup supplies standard rates and generation settles each provider snapshot.
// Related: internal/provider/connection/pricing.go, internal/agent/run/usage.go.
package model

import (
	"math"
	"slices"
	"strings"
	"unicode"

	"github.com/keonho-kim/meca/internal/diagnostics/catalog"
	"github.com/keonho-kim/meca/internal/diagnostics/fault"
)

type ModelCost struct {
	Provider  string  `json:"provider"`
	Model     string  `json:"model"`
	USD       float64 `json:"usd"`
	Estimated bool    `json:"estimated,omitempty"`
}

type Pricing struct {
	Provider, Model                         string
	Input, Cached, Output, Write, LongWrite float64
	LongContext                             int64
}

// Attribute prefers an explicit charge, including zero, over a standard-rate estimate.
func (p Pricing) Attribute(u *TokenUsage) {
	if p.Provider == "" || p.Model == "" {
		return
	}
	line := ModelCost{Provider: p.Provider, Model: p.Model}
	if u.Cost == nil {
		if p.Input == 0 {
			return
		}
		plain := u.Input - u.CacheRead - u.CacheWrite
		in := float64(plain) * p.Input
		cache := float64(u.CacheRead)*p.Cached +
			float64(u.CacheWrite-u.LongCacheWrite)*p.Write + float64(u.LongCacheWrite)*p.LongWrite
		out := float64(u.Output) * p.Output
		if p.LongContext > 0 && u.Input > p.LongContext {
			in *= 2
			cache *= 2
			out *= 1.5
		}
		u.Breakdown.InputUSD = in / 1e6
		u.Breakdown.CacheUSD = cache / 1e6
		u.Breakdown.OutputUSD = out / 1e6
		u.Cost = new((in + cache + out) / 1e6)
		line.Estimated = true
	}
	line.USD = *u.Cost
	u.Costs = []ModelCost{line}
}

// MergeCosts shares unchanged rows. Published snapshots are never mutated.
func MergeCosts(a, b []ModelCost) []ModelCost {
	if len(b) == 0 {
		return a
	}
	if len(a) == 0 {
		return b
	}
	rows := make([]ModelCost, len(a), len(a)+len(b))
	copy(rows, a)
	return mergeRows(rows, b)
}

func mergeRows(rows, b []ModelCost) []ModelCost {
	for _, item := range b {
		index := slices.IndexFunc(rows, func(row ModelCost) bool {
			return row.Provider == item.Provider && row.Model == item.Model
		})
		if index < 0 {
			rows = append(rows, item)
		} else {
			rows[index].USD += item.USD
			rows[index].Estimated = rows[index].Estimated || item.Estimated
		}
	}
	return rows
}

func (u TokenUsage) Estimated() bool {
	return slices.ContainsFunc(u.Costs, func(row ModelCost) bool { return row.Estimated })
}

func (u TokenUsage) checkCosts() error {
	var sum float64
	for _, row := range u.Costs {
		if row.Provider == "" || row.Model == "" || len(row.Provider) > 512 || len(row.Model) > 512 ||
			strings.ContainsFunc(row.Provider, unicode.IsControl) || strings.ContainsFunc(row.Model, unicode.IsControl) ||
			row.USD < 0 || math.IsNaN(row.USD) || math.IsInf(row.USD, 0) {
			return fault.Errorf(catalog.ModelInvalidProviderReportedCost)
		}
		sum += row.USD
	}
	if len(u.Costs) > 0 && (u.Cost == nil || sum > *u.Cost+1e-9*max(1, *u.Cost)) {
		return fault.Errorf(catalog.ModelInvalidProviderReportedCost)
	}
	return nil
}
