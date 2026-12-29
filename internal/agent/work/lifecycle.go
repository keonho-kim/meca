// Purpose: Map durable work and live assignment lifetimes to one observer contract.
// Pattern: State transitions independent of display labels.
// Usage: Scheduler, server, TUI and database use stable saved task identities.
// Related: internal/agent/work/assignment.go, internal/storage/sqlite/continuity.go.
package work

import "strconv"

const (
	Queued    = "queued"
	Running   = "running"
	Blocked   = "blocked"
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

// ActiveAssignment includes admitted dependencies waiting to launch.
func ActiveAssignment(state string) bool { return state == Queued || state == Running }

// RestoredState describes a durable snapshot before a new executor has started.
func RestoredState(state string) string {
	if ActiveAssignment(state) {
		return Suspended
	}
	return state
}
