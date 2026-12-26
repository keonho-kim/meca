// Purpose: Carry a complete collaboration view with optional activity boundaries.
// Pattern: Value contract shared by work rendering and context projection.
// Usage: Team provides offsets only for complete views. Other producers supply Text.
// Related: internal/agent/team/context_projection.go, internal/agent/context/observations.go.
package model

type WorkView struct {
	Text                       string
	ActivityStart, ActivityEnd int
}
