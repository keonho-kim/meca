// Purpose: Carry one on-demand snapshot of saved conversation usage.
// Pattern: Bounded read model.
// Usage: The terminal and server display the same totals without opening transcripts.
// Related: internal/storage/sqlite/report.go, internal/tui/view/usage.go.
package model

import "time"

type UsageDay struct {
	Tokens int64
	Cost   float64
}

type UsageReport struct {
	Total                 TokenUsage
	Sessions, Unavailable int
	Through               time.Time
	Days                  [14]UsageDay
}
