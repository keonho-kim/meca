// Purpose: Project every active owned command and the latest completed passive status without private logs.
// Pattern: Bounded room-owned transient observation.
// Usage: Public commits update participant statuses; current-work context formats the immutable snapshot.
// Related: internal/agent/team/publication.go, internal/agent/team/work_context.go.
package team

import (
	"fmt"
	"unicode/utf8"

	"github.com/keonho-kim/meca/internal/agent/team/channel"
	toolapi "github.com/keonho-kim/meca/internal/agent/tool"
)

type commandStatus struct {
	from, text string
	status     string
	sequence   int64
}

func writeCommandStatuses(out *overviewBuffer, statuses []commandStatus) {
	if len(statuses) == 0 {
		return
	}
	out.WriteString("\nCurrent command observations:\n")
	for _, status := range statuses {
		if out.shortened {
			break
		}
		fmt.Fprintf(out, "%s (#%d):\n%s\n", status.from, status.sequence, status.text)
	}
}

// Called at the same room-state boundary as the durable public cursor.
func (r *Room) updateCommandStatus(value channel.Message, process *toolapi.ProcessOutcome) {
	// A previous successful check is no longer current after a shared edit.
	if len(value.ChangedPaths) > 0 {
		for _, peer := range r.active {
			if peer.status.sequence != 0 {
				peer.status = commandStatus{}
				r.latestStatus = value.Sequence
			}
		}
	}
	live := r.active[value.From]
	if live == nil || !value.Observation || process == nil && live.status.sequence == 0 {
		return
	}
	r.latestStatus = value.Sequence
	live.status = commandStatus{}
	if process == nil {
		return
	}
	if toolapi.CommandActive(process.Status) {
		if live.statuses == nil {
			live.statuses = make(map[string]commandStatus)
		}
		live.statuses[process.CommandID] = commandStatus{from: value.From, text: compactCommandText(value.Text), status: process.Status, sequence: value.Sequence}
		return
	}
	delete(live.statuses, process.CommandID)
	if len(live.statuses) == 0 {
		live.statuses = nil
	}
	// Other outcomes are already delivered through the public inbox.
	if value.Passive {
		live.status = commandStatus{from: value.From, text: compactCommandText(value.Text), sequence: value.Sequence}
	}
}

func compactCommandText(text string) string {
	if len(text) <= 2048 {
		return text
	}
	end := 2048
	for end > 0 && !utf8.RuneStart(text[end]) {
		end--
	}
	return text[:end] + "…"
}
