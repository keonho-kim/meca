// Purpose: Describe redacted Swarm dashboard rows shared by the scheduler and observers.
// Pattern: Immutable event payload with stable identities within a request.
// Usage: Swarm publishes the initial rows once and sends individual revisions until completion.
// Related: internal/commands/teamrequest/dashboard.go, internal/serverapi/projection.go.
package work

import (
	"strconv"
	"strings"
)

type Assignment struct {
	ID                 string
	Slot, SourceTask   uint32
	Revision, Attempt  uint32
	Updated            string
	Status, Time, Mode string
	// Title is the redacted parent objective. Activity-only notices omit it.
	Title                          string
	Phase, Tool, Progress          string
	Author, Notify                 string
	QueuedMillis                   int64
	LaunchedMillis, FinishedMillis *int64
	Recipients, ChangedFiles       uint32
}

type AssignmentUpdate struct {
	Replace bool
	Rows    []Assignment
}

// ActivityText keeps attribution attached to the current message across updates.
func (a Assignment) ActivityText() string {
	if a.Author == "" {
		return a.Progress
	}
	label := a.Author
	if a.Notify != "" {
		var b strings.Builder
		b.WriteString(label)
		sep := " → "
		for recipient := range strings.SplitSeq(a.Notify, ",") {
			b.WriteString(sep)
			if _, err := strconv.ParseUint(recipient, 10, 64); err == nil {
				b.WriteByte('#')
			} else {
				b.WriteByte('@')
			}
			b.WriteString(recipient)
			sep = ", "
		}
		label = b.String()
	}
	if a.Progress != "" {
		label += " · " + a.Progress
	}
	return label
}
