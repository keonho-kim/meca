// Purpose: Project every active owned command and the latest completed passive status without private logs.
// Pattern: Bounded room-owned transient observation.
// Usage: Public commits update participant statuses; current-work context formats the immutable snapshot.
// Related: internal/agent/team/publication.go, internal/agent/team/work_context.go.
package team

import (
	"fmt"
	"slices"
	"unicode/utf8"

	"github.com/keonho-kim/meca/internal/agent/channel"
	"github.com/keonho-kim/meca/internal/agent/model"
	toolapi "github.com/keonho-kim/meca/internal/agent/tool"
	"github.com/keonho-kim/meca/internal/tools/codemode"
)

type commandStatus struct {
	from, text string
	status     string
	source     string
	sequence   int64
}

// Only the owner's paired automatic results carry comparable private receipts.
// A selected return value or missing result still needs the public status.
func (s commandStatus) coveredBy(messages []model.Message) bool {
	if s.source == "" {
		return false
	}
	for i := len(messages) - 1; i > 0; i-- {
		m := &messages[i]
		if m.Evidence == nil || len(m.Evidence.Checks) == 0 || !slices.Contains(m.Evidence.Sources, s.source) {
			continue
		}
		calls := messages[i-1].Calls
		return m.Role == "tool" && m.ToolName == codemode.Name && m.Content != "" && !m.TransientObservation &&
			len(calls) == 1 && calls[0].Name == m.ToolName && calls[0].ID == m.ToolCallID
	}
	return false
}

func (v *workProjection) writeCommandStatuses(out *overviewBuffer, covered []bool) {
	started := false
	for i, status := range v.statuses {
		if out.shortened {
			break
		}
		if coveredAt(covered, len(v.scopes)+i) {
			continue
		}
		if !started {
			out.WriteString("\nCurrent command observations:\n")
			started = true
		}
		fmt.Fprintf(out, "%s (#%d):\n%s\n", status.from, status.sequence, status.text)
	}
}

// Called at the same room-state boundary as the durable public cursor.
func (r *Room) updateCommandStatus(value channel.Message, process *toolapi.ProcessOutcome) {
	if r.handoff.sequence != 0 && (value.Observation || value.From == "user") {
		r.handoff = commandStatus{}
		r.latestStatus = value.Sequence
	}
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
		if value.Reference != nil && value.Reference.Sequence > 0 && process.Status == "exited" {
			live.status.source = toolapi.HistoryCall(value.Reference.Sequence)
		}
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
