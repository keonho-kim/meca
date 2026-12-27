// Purpose: Project prior completed work into evidence without replaying scripts.
// Pattern: Replace entire recoverable native pairs at a completed task boundary.
// Usage: Projection keeps the journal intact and leaves active native calls alone.
// Related: internal/agent/context/projection.go, internal/agent/run/code_finish.go.
package context

import (
	"strings"

	json "github.com/goccy/go-json"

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
		if e := p.sources[i].Evidence; e != nil && !successful(e.Checks) {
			continue
		}
		// A small mutation script is often the only record of the actual
		// replacement in the dialogue. Its success receipt only names the file.
		if facts := p.sources[i].Evidence; facts != nil && len(facts.Writes) > 0 && !p.sources[i].CompactScript && len(call.message.Calls[0].Arguments) <= tool.InlineEvidenceBytes {
			continue
		}
		receipt := archivedReceipt(m.Content, p.sources[i].ResultSequence)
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
		result.bytes = 0
	}
	flush()
	p.archived = through
}

// Trust only the runtime envelope, never keys in a script's returned JSON.
func archivedReceipt(body string, sequence int64) []byte {
	var v struct {
		Refs     []string `json:"saved_outputs"`
		Fallback struct {
			Outputs []struct {
				Saved  string `json:"saved_output"`
				Tool   string `json:"tool"`
				Action string `json:"action"`
			} `json:"outputs"`
			Truncated bool `json:"truncated"`
		} `json:"fallback"`
		Preview string
		Console json.RawMessage `json:"console"`
		Files   []string        `json:"written_files"`
		Result  json.RawMessage `json:"result"`
		Status  string          `json:"status"`
		Error   string          `json:"error"`
		Failure json.RawMessage `json:"last_tool_failure"`
		Events  json.RawMessage `json:"observations"`
	}
	if json.Unmarshal([]byte(body), &v) != nil || v.Error != "" || v.Status != "" || len(v.Failure)+len(v.Events)+len(v.Console) > 0 || v.Fallback.Truncated {
		return nil
	}
	if v.Preview != "" && sequence == 0 {
		return nil
	}
	if len(v.Result) == 0 && len(v.Refs) == 0 {
		for _, o := range v.Fallback.Outputs {
			// Older journals stored the operation in one field.
			read := o.Tool == "io" && o.Action == "read" || o.Tool == "io.read" || o.Tool == "read"
			if o.Saved == "" || !read {
				return nil
			}
			v.Refs = append(v.Refs, o.Saved)
		}
	}
	if len(v.Refs) == 0 && (sequence == 0 || len(v.Result) == 0) {
		return nil
	}
	for _, ref := range v.Refs {
		if strings.TrimSpace(ref) == "" {
			return nil
		}
	}
	// The inner tool references do not restore a computed return value.
	// Keep the value intact unless its own committed event is reachable.
	var restore string
	if (len(v.Result) > tool.InlineEvidenceBytes || v.Preview != "") && sequence > 0 {
		restore = tool.HistoryCall(sequence)
		// The enclosing result carries the original operation handles.
		v.Result, v.Refs = nil, nil
	}
	small, _ := json.Marshal(struct {
		Refs    []string        `json:"saved_outputs,omitempty"`
		Files   []string        `json:"written_files,omitempty"`
		Result  json.RawMessage `json:"result,omitempty"`
		Restore string          `json:"saved_result,omitempty"`
	}{v.Refs, v.Files, v.Result, restore})
	return small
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
func (p *Projection) selectReceipts(input Input) int {
	consumed := len(p.entries) - 1
	for consumed >= p.archived && !p.sources[consumed].AcknowledgesObservations() {
		consumed--
	}
	last := p.UnchangedMessages + p.omitted
	tail := 0
	// File views and deliberately recalled results share a comparison budget.
	// Incidental command output still uses the ordinary prefix cost policy.
	remaining := min(input.MaxBytes, tool.InlineOutputBytes)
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
		preserve := input.PreservePrefix && !comparing
		if comparing && active && remaining > 0 {
			view := e
			if e.repeatOf != 0 {
				view = &p.entries[e.repeatOf-1]
			}
			if !view.keep && view.condensed == "" && len(view.message.Content) > tool.InlineEvidenceBytes && len(view.message.Content) <= remaining {
				if lastWrite < 0 {
					remaining -= len(view.message.Content)
					view.keep = true
				} else if i < last && e.repeatOf == 0 && unaffected(facts, p.sources[i+1:lastWrite+1]) {
					preserve = true
				}
			}
		}
		keep := e.keep
		e.keep = false
		if !keep && i < consumed && e.condensed == "" && e.message.Role == "tool" && len(e.message.Content) > tool.InlineEvidenceBytes {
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
			if i < consumed && e.condensed != "" && e.visibleBytes != e.bytes-len(e.message.Content)+len(e.condensed) {
				tail = 0
			} else {
				tail += e.visibleBytes
			}
		}
	}
	return p.compareCommands(consumed, remaining)
}

// Byte lengths are relative estimates, never usage. Compare one additional
// cached read against writing the receipt and rebuilding the displaced tail.
func (e *projectedMessage) chooseReceipt(source *model.Message, price model.Pricing, preserve bool, displaced int) string {
	m := &e.message
	if !e.paired || source.ResultSequence <= 0 || m.ToolName != "codemode" || m.TransientObservation || len(m.Images) != 0 || (source.Evidence != nil && !successful(source.Evidence.Checks)) {
		return m.Content
	}
	read, write := price.Cached, max(price.Input, price.Write)
	if preserve && (write-read)*float64(displaced) >= read*float64(len(m.Content)) && displaced > 0 {
		return m.Content
	}
	short := archivedReceipt(m.Content, source.ResultSequence)
	if len(short) == 0 || len(short) >= len(m.Content) {
		return m.Content
	}
	if preserve && write > 0 && float64(len(short))*write+float64(displaced)*(write-read) >= float64(len(m.Content))*read {
		return m.Content
	}
	return string(short)
}
