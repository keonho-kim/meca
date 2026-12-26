// Purpose: Map durable work and live assignment lifetimes to one observer contract.
// Pattern: State transitions independent of display labels.
// Usage: Scheduler, server, TUI and database use stable saved task identities.
// Related: internal/agent/work/assignment.go, internal/storage/sqlite/continuity.go.
package work

import "strconv"

const (
	Suspended = "suspended"
	Cancelled = "cancelled"
)

func TaskKey(id int) string { return "task/" + strconv.Itoa(id) }

func InterruptedState(discard bool) string {
	if discard {
		return Cancelled
	}
	return Suspended
}

// RestoredState describes a durable snapshot before a new executor has started.
func RestoredState(state string) string {
	if state == "queued" || state == "running" {
		return Suspended
	}
	return state
}
