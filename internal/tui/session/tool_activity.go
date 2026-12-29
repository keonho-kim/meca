// Purpose: Preserve foldable pending tools independently from notices and observed command lifetimes.
// Pattern: Event-loop-owned presentation state.
// Usage: Runtime notifications update pending rows; chatLayout projects them with command snapshots.
// Related: internal/tui/session/runtime_events.go, internal/tui/session/command_activity.go.
package session

import (
	"slices"
	"strings"

	runrecord "github.com/keonho-kim/meca/internal/agent/record"
	toolapi "github.com/keonho-kim/meca/internal/agent/tool"
	"github.com/keonho-kim/meca/internal/tui/transcript"
	"github.com/keonho-kim/meca/internal/tui/viewport"
)

type pendingTool struct {
	callID, kind, summary, details string
	// The immutable call borrows argument bytes until completion; rebuilding
	// summaries must redact complete values before truncating their targets.
	call toolapi.Call
	run  string
}

type toolActivity struct {
	pending     []pendingTool
	batch       []viewport.Command
	commands    []toolapi.CommandRun
	text        string
	dirty       bool
	collapsed   bool
	maskVersion int
	views       map[string]transcript.CommandView
}

func (t *toolActivity) start(event *runrecord.Event, formatter transcript.Formatter) {
	if id := transcript.PendingCommand(*event.Call); id != "" && slices.ContainsFunc(t.commands, func(run toolapi.CommandRun) bool { return run.ID == id }) {
		return
	}
	block := formatter.ToolBlock(*event, false)
	entry := pendingTool{run: event.RunID, callID: event.ExecutionKey(), kind: event.Kind, call: *event.Call, summary: block.Summary, details: block.Details}
	if index := slices.IndexFunc(t.pending, func(p pendingTool) bool { return p.callID == entry.callID }); index >= 0 {
		t.pending[index] = entry
	} else {
		t.pending = append(t.pending, entry)
	}
	t.dirty = true
}

func (t *toolActivity) finish(event *runrecord.Event) {
	id := event.ExecutionKey()
	if index := slices.IndexFunc(t.pending, func(p pendingTool) bool { return p.callID == id }); index >= 0 {
		t.pending = slices.Delete(t.pending, index, index+1)
		t.dirty = true
	}
}

func (t *toolActivity) render(f transcript.Formatter, collapsed bool) string {
	version := -1
	if f.RedactionVersion != nil {
		version = f.RedactionVersion()
	}
	if !t.dirty && t.collapsed == collapsed && version >= 0 && t.maskVersion == version {
		return t.text
	}
	t.batch = nil
	if collapsed && len(t.pending) > 0 {
		batch := make([]viewport.Command, 0, len(t.pending))
		for _, p := range t.pending {
			c, ok := viewport.CommandOf(runrecord.Event{Kind: p.kind, RunID: p.run, Call: &p.call})
			if !ok {
				batch = nil
				break
			}
			batch = append(batch, c)
		}
		if len(batch) > 0 {
			for i := range t.pending {
				t.pending[i].details = ""
			}
			t.views = nil
			t.batch = batch
			t.text, t.dirty, t.collapsed, t.maskVersion = viewport.CommandSummary(batch, f.Language), false, true, version
			return t.text
		}
	}
	for i := range t.pending {
		pending := &t.pending[i]
		if version < 0 || t.maskVersion != version {
			block := f.ToolBlock(runrecord.Event{Kind: pending.kind, Call: &pending.call}, false)
			pending.summary, pending.details = block.Summary, ""
		}
		if collapsed {
			pending.details = ""
		} else if pending.details == "" {
			block := f.ToolBlock(runrecord.Event{Kind: pending.kind, Call: &pending.call}, true)
			pending.summary, pending.details = block.Summary, block.Details
		}
	}
	var text strings.Builder
	for id := range t.views {
		if !slices.ContainsFunc(t.commands, func(run toolapi.CommandRun) bool { return run.ID == id && toolapi.CommandActive(run.Status) }) {
			delete(t.views, id)
		}
	}
	if len(t.views) == 0 {
		t.views = nil
	}
	for _, pending := range t.pending {
		// A running command snapshot replaces its start row without duplicating it.
		index := slices.IndexFunc(t.commands, func(run toolapi.CommandRun) bool {
			return pending.callID != "" && run.ExecutionKey() == pending.callID && toolapi.CommandActive(run.Status)
		})
		if index >= 0 {
			text.WriteString(t.commandText(t.commands[index], f, collapsed))
		} else {
			body := pending.details
			if collapsed {
				body = pending.summary
			}
			text.WriteString(body)
		}
	}
	for _, run := range t.commands {
		if !slices.ContainsFunc(t.pending, func(p pendingTool) bool {
			return run.ExecutionKey() != "" && p.callID == run.ExecutionKey()
		}) {
			text.WriteString(t.commandText(run, f, collapsed))
		}
	}
	t.text, t.dirty = text.String(), false
	t.collapsed, t.maskVersion = collapsed, version
	return t.text
}

func (t *toolActivity) commandText(run toolapi.CommandRun, f transcript.Formatter, collapsed bool) string {
	view := t.views[run.ID]
	text := view.Render(run, f, collapsed)
	if toolapi.CommandActive(run.Status) && f.RedactionVersion != nil {
		if t.views == nil {
			t.views = make(map[string]transcript.CommandView)
		}
		t.views[run.ID] = view
	}
	return text
}

func (t *toolActivity) hasDetails() bool { return len(t.pending) > 0 || len(t.commands) > 0 }

func (a *app) clearToolActivity() { a.chat.toolActivity = toolActivity{}; a.chat.output.EndLiveTools() }
