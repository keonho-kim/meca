// Purpose: Fold consecutive script and host calls without altering their detail sources.
// Pattern: Presentation-only reduction over the changed transcript suffix.
// Usage: Prepare merges the pending tool block only across an uninterrupted boundary.
// Related: internal/tui/viewport/transcript_index.go, internal/tui/session/tool_activity.go.
package viewport

import (
	"maps"
	"strings"

	"github.com/keonho-kim/meca/internal/agent/record"
	"github.com/keonho-kim/meca/internal/agent/tool"
	"github.com/keonho-kim/meca/internal/tui/locale"
)

// Command holds identities and outcomes only. Arguments remain on their original blocks.
type Command struct {
	Effect                 tool.Effect
	Run, Agent, ID, Parent string
	Phase                  record.ToolPhase
	Kind                   commandKind
}

func CommandOf(e record.Event) (Command, bool) {
	if e.Call == nil || e.Call.Name != "codemode" && e.Call.ParentExecutionID == "" {
		return Command{}, false
	}
	return Command{e.DisplayEffect(), e.RunID, e.Agent, e.ExecutionKey(), e.Call.ParentExecutionID, e.ToolPhase(), commandCategory(e.Call.Name)}, true
}

type commandTail struct {
	start, last int
	ledger      commandLedger
}

type commandBatch struct {
	pending *Block
	first   *Command
	joined  bool
}

// A terminal event replaces its running state. A script with children counts
// only when a failure was not already accounted for by a child.
type commandState struct {
	control          string
	effect           tool.Effect
	kind             commandKind
	phase            record.ToolPhase
	children, errors int
}

type commandCounts struct {
	effects                                     map[tool.Effect]int
	running, done, failed, interrupted, skipped int
	actions                                     [kindCount]int
}
type commandLedger struct {
	counts commandCounts
	seen   map[string]commandState
}

func (c *commandCounts) adjust(state commandState, delta int) {
	if state.phase == "" || state.children > 0 && !independent(state.effect.Kind) && (state.errors > 0 || !failure(state.phase)) {
		return
	}
	if effect := state.effect; effect.Kind != "" && (state.phase == record.ToolSucceeded || effect.Kind == "processStarted") {
		if c.effects == nil {
			c.effects = make(map[tool.Effect]int)
		}
		weight := max(1, int(effect.Count))
		effect.Count = 0
		c.effects[effect] += weight * delta
		if c.effects[effect] == 0 {
			delete(c.effects, effect)
		}
		return
	}
	c.actions[state.kind] += delta
	switch state.phase {
	case record.ToolSucceeded:
		c.done += delta
	case record.ToolFailed:
		c.failed += delta
	case record.ToolSkipped:
		c.skipped += delta
	case record.ToolInterrupted:
		c.interrupted += delta
	default:
		c.running += delta
	}
}
func failure(phase record.ToolPhase) bool {
	return phase == record.ToolFailed || phase == record.ToolInterrupted
}

func (l *commandLedger) add(c Command) {
	if l.seen == nil {
		l.seen = make(map[string]commandState)
	}
	old := l.seen[c.ID]
	settledCall := old.phase != "" && old.phase != record.ToolPending && old.phase != record.ToolRunning
	if old.phase == c.Phase && old.effect == c.Effect || settledCall && (c.Phase == record.ToolRunning || c.Phase == record.ToolPending) {
		return
	}
	if c.Parent != "" {
		parent := l.seen[c.Parent]
		switch c.Effect.Kind {
		case "stopRequested", "awaiting", "teamWait":
			parent.control = c.ID
			if settled(parent.effect.Kind) {
				c.Effect = parent.effect
			}
		}
		l.counts.adjust(parent, -1)
		if old.phase == "" {
			parent.children++
		}
		if failure(old.phase) {
			parent.errors--
		}
		if failure(c.Phase) {
			parent.errors++
		}
		l.counts.adjust(parent, 1)
		l.seen[c.Parent] = parent
	}
	if old.control != "" && settled(c.Effect.Kind) {
		control := l.seen[old.control]
		l.counts.adjust(control, -1)
		control.effect = c.Effect
		l.seen[old.control] = control
		l.counts.adjust(control, 1)
	}
	l.counts.adjust(old, -1)
	old.phase, old.kind, old.effect = c.Phase, c.Kind, c.Effect
	l.counts.adjust(old, 1)
	if c.ID != "" {
		l.seen[c.ID] = old
	}
}

// Pending events are a small overlay. Copy just the touched identities so
// cancellation or an intervening thought can remove it without a rollback.
func (l commandLedger) summary(pending []Command, lang locale.Language) string {
	if len(pending) > 0 {
		overlay := make(map[string]commandState, len(pending))
		for _, c := range pending {
			if c.ID != "" {
				overlay[c.ID] = l.seen[c.ID]
			}
			if c.Parent != "" {
				overlay[c.Parent] = l.seen[c.Parent]
			}
		}
		l.seen = overlay
		l.counts.effects = maps.Clone(l.counts.effects)
		for _, c := range pending {
			l.add(c)
		}
	}
	return l.counts.label(lang)
}

func CommandSummary(calls []Command, lang locale.Language) string {
	return (commandLedger{}).summary(calls, lang)
}

func (t *Transcript) pendingCommands(v *View, live []*Block) {
	var pending *Block
	var first *Command
	if v.grouped() {
		for _, b := range live {
			if len(b.Commands) > 0 {
				pending = b
				first = &b.Commands[0]
				break
			}
			if b.Text != "" {
				break
			}
		}
	}
	if first != t.batch.first {
		t.batch = commandBatch{pending: pending, first: first}
		if t.tail != nil && v.dirtyID == 0 && t.tail.start < len(v.Blocks) {
			v.dirtyID = v.Blocks[t.tail.start].ID
		}
	}
}

// Rewind to the start of a joined row when a child changes, or a new call
// extends the tail. Team attribution stays on the first visible header.
func commandStart(blocks []Block, index int) int {
	if index > 0 && index < len(blocks) && blocks[index-1].KeepWithNext {
		index--
	}
	for index > 0 && len(blocks[index-1].Commands) > 0 {
		index--
		if index > 0 && blocks[index-1].KeepWithNext {
			index--
		}
	}
	return index
}

func (t *Transcript) commandBlock(v *View, start int) (*Block, int) {
	blocks := v.Blocks
	base := &blocks[start]
	first := base.Commands[0]
	var ledger commandLedger
	last := start
	if tail := t.tail; tail != nil && tail.start == start {
		last, ledger = tail.last, tail.ledger
	} else {
		ledger.add(first)
	}
	for next := nextCommand(blocks, last); next >= 0; next = nextCommand(blocks, next) {
		ledger.add(blocks[next].Commands[0])
		last = next
	}
	var pending []Command
	if last == len(blocks)-1 {
		t.tail = &commandTail{start, last, ledger}
		p := t.batch.first
		t.batch.joined = p != nil && first.Agent == p.Agent && first.Run == p.Run
		if t.batch.joined {
			pending = t.batch.pending.Commands
		}
	}
	label := ledger.summary(pending, v.Language)
	if v.ToolExpanded(base.ID) {
		label = strings.TrimSuffix(label, "›") + "⌄"
	}
	return &Block{ID: base.ID, Commands: base.Commands, Text: label, Thinking: true, SpaceAfter: 1}, last
}
