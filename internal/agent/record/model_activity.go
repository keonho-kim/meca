// Purpose: Describe the timing source and live output speed of one model attempt.
// Pattern: Measurement values independent of terminal rendering.
// Usage: The runner records attempt metadata and sends transient snapshots to TUI subscribers.
// Related: internal/agent/run/attempt_metrics.go, internal/agent/record/events.go.
package record

import (
	"time"

	"github.com/keonho-kim/meca/internal/agent/inference"
)

type OutputSpeed struct {
	Source string `json:"source"`
	Throughput
}

type ModelActivity struct {
	ReceivedBytes        int64
	Role                 inference.Role
	Started, FirstOutput time.Time
	Finished             bool
	Speed                OutputSpeed
}

// NextIndicator reduces the transient preparation state of one participant.
// A late finish can only retire its own phase. Tool execution is tracked
// separately by execution key and can outlive a model decision.
func (e *Event) NextIndicator(current string) string {
	switch e.Kind {
	case "compaction_started", "tool_input_started":
		return e.Kind
	case "compaction", "compaction_finished":
		if current == "compaction_started" {
			return ""
		}
	case "generation_started", "generation_finished", "usage", "retry", "tool_started":
		if current == "tool_input_started" {
			return ""
		}
	case "team_notice":
		if e.TeamEnded() {
			return ""
		}
	}
	return current
}
