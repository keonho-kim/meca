// Purpose: Keep dialogue and execution facts separate from recoverable tool bodies.
// Pattern: Typed projection with no raw arguments, tool results or diagnostics.
// Usage: SQLite supplies selected speech and event metadata in timeline order.
// Related: internal/agent/compact/types.go, internal/storage/sqlite/memory_sources.go.
package history

import (
	"strconv"
	"strings"

	"github.com/keonho-kim/meca/internal/agent/compact"
	"github.com/keonho-kim/meca/internal/agent/model"
	"github.com/keonho-kim/meca/internal/agent/tool"
)

// Speech preserves instructions, responses and actual public discussions.
func Speech(sequence int64, m model.Message) compact.Record {
	r := compact.Record{Sequence: sequence}
	switch m.Role {
	case "user", "assistant":
		r.Role = m.Role
		if m.Role == "assistant" && m.Incomplete {
			r.Role = "unfinished_assistant_draft"
		}
	case "system":
		if m.Source == nil || (m.Source.Kind != "team_message" && m.Source.Kind != "team_discussion") {
			return r
		}
		r.Role = "peer"
	default:
		return r
	}
	r.Text = m.Content
	return r
}

// ExecutionFact is the complete allowlist of tool metadata available to compaction.
type ExecutionFact struct {
	Name, Status, Code, Process, CommandID string
	ExitCode                               int
	Changes                                []struct{ Action, Path, Destination string }
	Reference                              int64
	Path                                   string
}

func (f ExecutionFact) Record(sequence int64) compact.Record {
	r := compact.Record{Sequence: sequence, Role: "outcome"}
	var out strings.Builder
	out.WriteString(f.Name)
	if f.Status != "tool_succeeded" && f.Status != "command_finished" {
		r.Role = "failure"
		out.WriteString(" " + f.Status)
	}
	if f.Code != "" {
		r.Role = "failure"
		out.WriteString(" " + f.Code)
	}
	if f.Process != "" {
		if tool.CommandActive(f.Process) {
			out.WriteString(" " + f.Process)
			if f.CommandID != "" {
				out.WriteString(" command_id=" + f.CommandID)
			}
		} else {
			out.WriteString(" exit=" + strconv.Itoa(f.ExitCode))
			if f.ExitCode != 0 {
				r.Role = "failure"
			}
		}
	}
	for _, change := range f.Changes {
		out.WriteByte(' ')
		if change.Action != f.Name {
			out.WriteString(change.Action + " ")
		}
		out.WriteString(change.Path)
		if change.Destination != "" {
			out.WriteString(" -> " + change.Destination)
		}
	}
	// Under pressure, recoverable observations must yield to confirmed
	// changes, live processes, decisions and unresolved failures.
	if f.Reference > 0 && f.Process == "" && len(f.Changes) == 0 && r.Role == "outcome" {
		r.Role = "observation"
	}
	if f.Reference > 0 {
		out.WriteString(" r" + strconv.FormatInt(f.Reference, 10))
		if f.Path != "" && len(f.Changes) == 0 {
			out.WriteString(" " + f.Path)
		}
	}
	r.Text = strings.TrimSpace(out.String())
	return r
}
