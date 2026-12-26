// Purpose: Fit one chronological summary request while protecting current user constraints.
// Pattern: Bounded source selection.
// Usage: Controller adds projected records, then sends one packet to summarize.
// Related: internal/agent/compact/controller.go, internal/storage/history/compaction.go.
package compact

import (
	"bytes"
	"container/list"
	"encoding/json"
	"strings"
	"unicode/utf8"

	diagcatalog "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	faults "github.com/keonho-kim/meca/internal/diagnostics/fault"
)

type sourceEntry struct {
	encoded   json.RawMessage
	mandatory bool
}

type sourcePayload struct{ Role, Text string }

func (p sourcePayload) matches(other sourcePayload) bool {
	if p.Role != other.Role || len(p.Text) != len(other.Text) {
		return false
	}
	// Reject different endings before scanning a potentially long common prefix.
	suffixStart := max(0, len(p.Text)-8)
	return p.Text[suffixStart:] == other.Text[suffixStart:] && p.Text == other.Text
}

type sourceBuffer struct {
	entries                         list.List
	queues                          [4][]*list.Element
	laneBytes                       [4]int
	optional                        int
	clipped                         bool
	bytes, required, limit, omitted int
	lastInput                       sourcePayload
	lastAvailable                   int
}

func (b *sourceBuffer) addArchived(text string, redact func(string) string) error {
	// Leave room for the newer user constraints. Measure the encoded envelope,
	// including escaping, before selecting the recoverable excerpt.
	limit := b.limit / 2
	if len(text) <= limit {
		if data, err := json.Marshal(sourcePayload{"user", redact(text)}); err == nil && len(data)+1 <= limit {
			return b.add(Record{Role: "user", Text: text}, redact)
		}
	}
	if limit < 512 {
		return faults.Errorf(diagcatalog.CompactCompactionUserInstructionsExceedTheAvailableSummary)
	}
	b.clipped = true
	return b.add(Record{Role: "user", Text: sourceExcerpt(text, (limit-64)/6)}, redact)
}

func (b *sourceBuffer) add(record Record, redact func(string) string) error {
	if strings.TrimSpace(record.Text) == "" {
		return nil
	}
	mandatory := record.Role == "user"
	text := record.Text
	available := b.limit - b.required
	if !mandatory {
		limit := MaxBodyBytes
		if b.optional > 0 {
			available = min(available, b.optional)
			// Leave room for other decisions, unresolved failures and outcomes.
			limit = max(512, b.optional/8)
			if record.Role == "assistant" || record.Role == "failure" {
				limit = min(limit, 1024)
			}
		}
		if available >= 512 {
			limit = min(limit, available)
		} else if len(text) > available {
			b.omitted++
			return nil
		}
		if len(text) > limit {
			b.clipped = true
		}
		text = sourceExcerpt(text, limit)
	}
	input := sourcePayload{record.Role, redact(text)}
	if !mandatory && b.lastAvailable > 0 && b.lastAvailable == available && b.lastInput.matches(input) {
		return nil
	}
	payload := input
	encoded, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	if !mandatory && len(encoded)+1 > available && available >= 512 {
		// JSON can encode one byte as six ASCII bytes (\uXXXX). Keep both
		// ends of an oversized observation and reserve its envelope overhead.
		b.clipped = true
		payload.Text = sourceExcerpt(payload.Text, (available-64)/6)
		encoded, err = json.Marshal(payload)
		if err != nil {
			return err
		}
	}
	priority := 0
	switch record.Role {
	case "outcome":
		priority = 1
	case "assistant", "peer":
		priority = 2
	case "failure":
		priority = 3
	}
	size := len(encoded) + 1
	if !mandatory && b.entries.Len() > 0 {
		last := b.entries.Back().Value.(sourceEntry)
		if !last.mandatory && bytes.Equal(last.encoded, encoded) {
			return nil
		}
	}
	if mandatory && b.required+size > b.limit {
		return faults.Errorf(diagcatalog.CompactCompactionUserInstructionsExceedTheAvailableSummary)
	}
	limit := b.limit
	if !mandatory {
		if size > available {
			b.omitted++
			return nil
		}
		limit = b.required + available
	}
	for b.bytes+size > limit {
		i := 0
		for i < len(b.queues) && len(b.queues[i]) == 0 {
			i++
		}
		if i == len(b.queues) {
			return faults.Errorf(diagcatalog.CompactCompactionSourceBudgetExhausted)
		}
		// Receipts and decisions each need room. A long series of failures
		// must not erase every successful effect or peer decision.
		if b.optional > 0 && i > 0 {
			for k := i + 1; k < len(b.queues); k++ {
				if b.laneBytes[k] > b.laneBytes[i] {
					i = k
				}
			}
		}
		if !mandatory && i > priority && (priority == 0 || b.optional == 0 || b.laneBytes[i] <= b.laneBytes[priority]+size) {
			b.omitted++
			return nil
		}
		queue := &b.queues[i]
		remove := (*queue)[0]
		entry := remove.Value.(sourceEntry)
		if remove == b.entries.Back() {
			b.lastInput, b.lastAvailable = sourcePayload{}, 0
		}
		b.bytes -= len(entry.encoded) + 1
		b.laneBytes[i] -= len(entry.encoded) + 1
		(*queue)[0] = nil
		*queue = (*queue)[1:]
		if len(*queue) == 0 {
			*queue = nil
		}
		b.entries.Remove(remove)
		b.omitted++
	}
	if mandatory {
		b.required += size
	}
	// Keep only the last optional input, bounded by its retained encoding.
	b.lastInput, b.lastAvailable = sourcePayload{}, 0
	if !mandatory && len(input.Text) <= len(encoded) {
		b.lastInput, b.lastAvailable = input, available
	}
	entry := b.entries.PushBack(sourceEntry{encoded, mandatory})
	if !mandatory {
		b.queues[priority] = append(b.queues[priority], entry)
		b.laneBytes[priority] += size
	}
	b.bytes += size
	return nil
}

func (b *sourceBuffer) packet() []json.RawMessage {
	out := make([]json.RawMessage, 0, b.entries.Len())
	for entry := b.entries.Front(); entry != nil; entry = entry.Next() {
		out = append(out, entry.Value.(sourceEntry).encoded)
	}
	return out
}

func (b *sourceBuffer) refit(limit int, redact func(string) string) (*sourceBuffer, error) {
	next := &sourceBuffer{limit: limit, omitted: b.omitted}
	for entry := b.entries.Front(); entry != nil; entry = entry.Next() {
		var record Record
		if err := json.Unmarshal(entry.Value.(sourceEntry).encoded, &record); err != nil {
			return nil, err
		}
		if err := next.add(record, redact); err != nil {
			return nil, err
		}
	}
	return next, nil
}

// sourceExcerpt bounds a recoverable observation without splitting UTF-8.
func sourceExcerpt(text string, limit int) string {
	if len(text) <= limit {
		return text
	}
	marker := "\n[excerpt; full source retained in session history]\n"
	if limit < len(marker) {
		head := max(0, limit)
		for head > 0 && !utf8.RuneStart(text[head]) {
			head--
		}
		return text[:head]
	}
	available := limit - len(marker)
	head := available / 2
	for head > 0 && !utf8.RuneStart(text[head]) {
		head--
	}
	tail := len(text) - (available - available/2)
	for tail < len(text) && !utf8.RuneStart(text[tail]) {
		tail++
	}
	return text[:head] + marker + text[tail:]
}
