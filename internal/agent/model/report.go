// Purpose: Carry one on-demand snapshot of saved conversation usage.
// Pattern: Bounded read model.
// Usage: The terminal and server display the same totals without opening transcripts.
// Related: internal/storage/sqlite/report.go, internal/tui/view/usage.go.
package model

import "time"

const UsageDays = 14

// Priced distinguishes a reported zero from no price. Partial signals
// requests missing a charge, even when others on the same day were priced.
type UsageDay struct {
	Tokens                     int64
	Cost                       float64
	Priced, Partial, Estimated bool
}

// ProviderTrend uses the same oldest-first UTC dates as UsageReport.Days.
// An unnamed series with Other=false holds charges without attribution.
type ProviderTrend struct {
	Provider  string
	Other     bool
	Estimated bool
	Total     float64
	USD       [UsageDays]float64
}

type UsageReport struct {
	Total                 TokenUsage
	Sessions, Unavailable int
	Through               time.Time
	Days                  [UsageDays]UsageDay
	Providers             []ProviderTrend
}
