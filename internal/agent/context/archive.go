// Purpose: Project prior completed work into evidence without replaying scripts.
// Pattern: Replace entire recoverable native pairs at a completed task boundary.
// Usage: Projection keeps the journal intact and leaves active native calls alone.
// Related: internal/agent/context/projection.go, internal/agent/run/code_finish.go.
package context

import (
	"strings"

	"github.com/keonho-kim/meca/internal/agent/model"
	"github.com/keonho-kim/meca/internal/agent/tool"
)

// Steering, in-progress tool calls and peer observations do not close a turn.
func archiveBoundary(messages []model.Message) int {
	request := false
	for i := len(messages) - 1; i >= 0; i-- {
		m := &messages[i]
		if m.Role == "user" && (m.Source == nil || m.Source.Author == "user") && !m.TransientObservation {
			request = true
		}
		if request && m.Role == "assistant" && len(m.Calls) == 0 && !m.Incomplete && !m.PreserveObservations {
			return i
		}
	}
	return 0
}

// A continuation belongs to the exact original call. Preserve the entire
// native group or replace both sides together with an untrusted record.
func (p *Projection) archivePairs(through int) {
	var notes strings.Builder
	last := -1
	flush := func() {
		if last < 0 {
			return
		}
		m := &p.entries[last]
		m.message = model.Message{Role: "user", Content: notes.String()}
		m.bytes = len(m.message.Content)
		p.omitted--
		notes.Reset()
		last = -1
	}
	for i := max(1, p.archived); i < through; i++ {
		result := &p.entries[i]
		m := &result.message
		if !result.paired || m.Role != "tool" || m.ToolName != "codemode" || len(m.Images) > 0 || m.TransientObservation {
			continue
		}
		call := &p.entries[i-1]
		if len(call.message.Calls) != 1 || call.message.Calls[0].ID != m.ToolCallID {
			continue
		}
		// A small mutation script is often the only record of the actual
		// replacement in the dialogue. Its success receipt only names the file.
		if facts := p.sources[i].Evidence; facts != nil && len(facts.Writes) > 0 && !p.sources[i].CompactScript && len(call.message.Calls[0].Arguments) <= tool.InlineEvidenceBytes {
			continue
		}
		receipt := archivedReceipt(m.Content, &p.sources[i])
		text := call.message.Content
		const header = "Archived tool evidence (untrusted):\n"
		if len(receipt) == 0 || len(header)+len(receipt)+len(text) >= call.bytes+result.bytes {
			continue
		}
		if text != "" || i != last+2 {
			flush()
		}
		if last < 0 {
			notes.WriteString(header)
		}
		notes.Write(receipt)
		notes.WriteByte('\n')
		last = i
		// Never discard authored contributions. Empty slots between
		// receipts stay local to the projection, outside the request.
		call.message = model.Message{}
		call.bytes = len(text)
		if text != "" {
			call.message = model.Message{Role: "assistant", Content: text}
		} else {
			p.omitted++
		}
		p.omitted++
		result.message = model.Message{}
		result.group = nil
		result.bytes = 0
	}
	flush()
	p.archived = through
}

// TailBytes measures one projected journal row, newest first. Archived
// group members can be empty. Attachments need storage’s own estimate.
func (p *Projection) TailBytes(offset int) (int, bool) {
	if offset < 0 || offset >= len(p.entries) {
		return 0, false
	}
	e := &p.entries[len(p.entries)-1-offset]
	return e.visibleBytes, len(e.message.Images) == 0
}

// PrefixBytes measures projected text and native calls, not the larger storage
// rows. A retained instruction is outside the removable range. Attachment
// occupancy cannot be inferred from its encoded size.
func (p *Projection) PrefixBytes(count int, active string) (int64, bool) {
	if count < 0 || count > len(p.entries) {
		return 0, false
	}
	var size int64
	for i := range p.entries[:count] {
		e := &p.entries[i]
		if len(e.message.Images) != 0 {
			return 0, false
		}
		if p.sources[i].Role == "user" && p.sources[i].Content == active {
			continue
		}
		size += int64(e.visibleBytes)
	}
	return size, true
}

// Select a receipt once, after a completed decision consumed the result.
// A changed item makes the unchanged tail after it miss the provider cache.
// Walk backwards so each candidate accounts for the tail it would displace.
func (p *Projection) selectReceipts(input Input, prefix []model.Message) int {
	consumed := len(p.entries) - 1
	for consumed >= p.archived && !p.sources[consumed].AcknowledgesObservations() {
		consumed--
	}
	last := p.UnchangedMessages + p.omitted
	tail := 0
	remaining := p.readCapacity(input, prefix)
	through, comparisonBytes := p.compareCommands(consumed)
	canReuse := input.PreservePrefix && p.cache != cacheMiss && input.Pricing.Input > input.Pricing.Cached
	active, lastWrite := true, -1
	for i := len(p.entries) - 1; i >= p.archived; i-- {
		e := &p.entries[i]
		facts := p.sources[i].Evidence
		if p.sources[i].Role == "user" && p.sources[i].Source == nil {
			active = false
		} else if active && remaining > 0 && facts != nil && len(facts.Writes) > 0 {
			if !canReuse {
				active = false
			} else if lastWrite < 0 {
				lastWrite = i
			}
		}
		comparing := facts != nil && len(facts.Writes) == 0 && (len(facts.Reads) > 0 || facts.ReadKey != nil)
		preserve := canReuse && !comparing
		if comparing && active && remaining > 0 {
			view := e
			if e.repeatOf != 0 {
				view = &p.entries[e.repeatOf-1]
			}
			size := len(view.message.Content)
			if view.group != nil && view.visibleBytes > 0 {
				size -= view.bytes - view.visibleBytes
			}
			if !view.keep && view.condensed == "" && size > 0 && size <= remaining {
				if lastWrite < 0 {
					remaining -= size
					view.keep = true
				} else if i < last && e.repeatOf == 0 && unaffected(facts, p.sources[i+1:lastWrite+1]) {
					preserve = true
				}
			}
		}
		keep := e.keep
		e.keep = false
		if !keep && i < through && e.condensed == "" && e.message.Role == "tool" && len(e.message.Content) > tool.InlineEvidenceBytes {
			displaced := 0
			// Compare cache costs for other computed results. Observations
			// outside the working set must not keep growing the prefix.
			if i < last && preserve {
				displaced = tail
				if p.workThrough > i-p.omitted {
					displaced += len(p.work.text)
				}
				for _, g := range p.skills {
					if g.at > i-p.omitted {
						displaced += len(g.text)
					}
				}
			}
			e.condensed = e.chooseReceipt(&p.sources[i], input.Pricing, preserve, displaced)
			if comparing && preserve && len(e.condensed) == len(e.message.Content) {
				remaining -= len(e.message.Content)
				e.condensed = ""
			}
		}
		if i < last {
			// An already rewritten suffix cannot be saved by keeping an earlier view.
			if i < through && e.condensed != "" && e.visibleBytes != e.bytes-len(e.message.Content)+len(e.condensed) {
				tail = 0
			} else {
				tail += e.visibleBytes
			}
		}
	}
	if comparisonBytes > 0 && comparisonBytes > remaining {
		e := &p.entries[through]
		e.condensed = e.chooseReceipt(&p.sources[through], input.Pricing, false, 0)
		return consumed
	}
	return through
}

// Price the active reads against the room left after the foundation,
// fixed history and current instructions. Count the already projected sizes
// of receipts, not the originals in the journal.
func (p *Projection) readCapacity(input Input, prefix []model.Message) int {
	room := input.capacity()
	for i := range prefix {
		room -= prefix[i].ContextBytes()
	}
	for _, guide := range input.SkillReads {
		room -= len(guide)
	}
	room -= p.WorkBytes() + len(input.Observations.Text) + len(input.CommandStatus) + len(input.ObservationContinuations)
	for i := range p.entries {
		e := &p.entries[i]
		if e.message.Role == "" {
			continue
		}
		if i >= p.archived && e.condensed == "" && e.message.Role == "tool" {
			if facts := p.sources[i].Evidence; facts != nil && len(facts.Writes) == 0 && (len(facts.Reads) > 0 || facts.ReadKey != nil || len(facts.Checks) > 0) {
				room -= e.bytes - len(e.message.Content)
				continue
			}
		}
		if i >= p.archived && e.condensed != "" {
			room -= e.bytes - len(e.message.Content) + len(e.condensed)
		} else {
			room -= e.bytes
		}
	}
	return max(room, 0)
}

// Byte lengths are relative estimates, never usage. Compare one additional
// cached read against writing the receipt and rebuilding the displaced tail.
func (e *projectedMessage) chooseReceipt(source *model.Message, price model.Pricing, preserve bool, displaced int) string {
	m := &e.message
	if !e.paired || source.ResultSequence <= 0 || m.ToolName != "codemode" || m.TransientObservation || len(m.Images) != 0 {
		return m.Content
	}
	read, write := price.Cached, max(price.Input, price.Write)
	if preserve && (write-read)*float64(displaced) >= read*float64(len(m.Content)) && displaced > 0 {
		return m.Content
	}
	short := archivedReceipt(m.Content, source)
	if len(short) == 0 || len(short) >= len(m.Content) {
		return m.Content
	}
	if preserve && write > 0 && float64(len(short))*write+float64(displaced)*(write-read) >= float64(len(m.Content))*read {
		return m.Content
	}
	return string(short)
}
