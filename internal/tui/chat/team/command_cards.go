// Purpose: Reconcile peer command cards and refresh their redacted content.
// Pattern: Command projections by execution identity and credential revision.
// Usage: Team command events and presentation ticks update existing cards.
// Related: internal/tui/chat/team/state.go, internal/tui/transcript/commands.go.
package team

import (
	toolapi "github.com/keonho-kim/meca/internal/agent/tool"
	"github.com/keonho-kim/meca/internal/tui/transcript"
	"github.com/keonho-kim/meca/internal/tui/viewport"
)

func (s *State) Commands(agent string, commands []toolapi.CommandRun, f transcript.Formatter, output *viewport.View) {
	for _, command := range commands {
		id := commandKey(agent, command.ID)
		block, found := s.tools[id]
		if !found {
			pending := toolCallKey(agent, command.ExecutionKey())
			block, found = s.tools[pending]
			if found {
				delete(s.tools, pending)
			}
		}
		if block.body == 0 || block.status != "" && !toolapi.CommandActive(block.status) {
			continue
		}
		if !block.paired(output) {
			block.maskVersion = commandMaskVersion(f)
			block.show(agent, false, f.CommandBlock(command), f, output)
		}
		block.refreshCommand(command, f, output)
		output.Update(block.header, f.TeamCommandHeader(agent, command))
		s.tools[id] = block
	}
}

func commandMaskVersion(f transcript.Formatter) int {
	if f.RedactionVersion != nil {
		return f.RedactionVersion()
	}
	return -1
}

func (b *toolDisplay) refreshCommand(run toolapi.CommandRun, f transcript.Formatter, output *viewport.View) {
	version := commandMaskVersion(f)
	remask := version < 0 || version != b.maskVersion
	if !remask && run.Status == b.status {
		return
	}
	applied := output.Revise(b.body, func(value *viewport.Block) {
		if remask {
			remaskCommand(value, f, version)
		}
		if b.status != run.Status {
			value.Summary = f.CommandSummary(run)
			if value.Details == "" {
				value.Text = value.Summary
			}
		}
	})
	if applied {
		b.status, b.maskVersion = run.Status, version
	}
}

func remaskCommand(value *viewport.Block, f transcript.Formatter, version int) {
	summary := f.Redact(value.Summary)
	if version >= 0 && value.DetailRef != nil {
		// Reload visible originals with the current mask instead of rescanning
		// a potentially large stale formatted body on the event loop.
		value.Text, value.Details, value.Changes = summary, "", nil
	} else {
		text := f.Redact(value.Text)
		if value.Details == value.Text {
			value.Details = text
		} else if value.Details != "" {
			value.Details = f.Redact(value.Details)
		}
		value.Text = text
	}
	value.Summary = summary
}
