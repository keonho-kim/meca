// Purpose: Reuse a bounded immutable prefix while encoding every uncached request fragment.
// Pattern: Prefix reconciliation with request-owned overflow segments.
// Usage: Encoder keeps only complete source groups that fit alongside its tool schema.
// Related: internal/provider/protocol/encoder.go, internal/provider/protocol/response_input.go.
package protocol

import (
	"github.com/keonho-kim/meca/internal/provider/connection"
)

type encodedMessage struct {
	key    wireIdentity
	source sourcePosition
	json   []byte
}

// Token counting and generation consume the same verified prefix and delimiters.
type historyArray struct {
	parts [][]byte
	size  int
	comma []byte
}

func (h requestHeader) startHistory(field string, messages []Message) (historyArray, [][]byte, []Message) {
	var prefix [][]byte
	if len(messages) > 0 && len(messages[0].prefix) > 0 {
		prefix, messages = messages[0].prefix, messages[1:]
	}
	count := len(prefix) + len(messages)
	parts, size := h.appendTo(make([][]byte, 0, 2*count+5), field)
	return historyArray{parts: parts, size: size}, prefix, messages
}

func (a *historyArray) add(data []byte) {
	if len(data) == 0 {
		return
	}
	if a.comma == nil {
		a.comma = []byte(",")
	} else {
		a.parts = append(a.parts, a.comma)
		a.size++
	}
	a.parts = append(a.parts, data)
	a.size += len(data)
}

func (a historyArray) finish() Body {
	return Body{parts: append(a.parts, []byte("]}")), size: a.size + 2}
}

func (e *Encoder) encodeHistory(header requestHeader, field string, messages []Message) (Body, error) {
	array, prefix, messages := header.startHistory(field, messages)
	previous := e.history
	e.history, e.retained = e.history[:0], 0
	for i, data := range prefix {
		array.add(data)
		// A prepared request may outlive the encoder budget that produced it.
		if i >= len(previous) || i != len(e.history) {
			continue
		}
		entry := &previous[i]
		if len(data) != len(entry.json) || len(data) > 0 && &data[0] != &entry.json[0] || e.retained+entry.retainedBytes()+e.tools.bytes > e.limit() {
			continue
		}
		e.history = e.history[:i+1]
		e.retained += entry.retainedBytes()
	}
	unchanged := true
	for j, message := range messages {
		i := len(prefix) + j
		var entry encodedMessage
		unchanged = unchanged && i < len(previous) && !message.transient && previous[i].matches(message)
		if unchanged {
			entry = previous[i]
		} else {
			content, err := e.encodeMessage(message)
			if err != nil {
				return Body{}, err
			}
			entry.json = content
			if !message.transient && i == len(e.history) {
				if message.source.group != nil {
					entry.source = message.source
				} else {
					entry.key = identifyWire(message)
				}
			}
		}
		array.add(entry.json)
		// Once the prefix fills, overflow belongs only to the replayable Body.
		if !message.transient && i == len(e.history) && e.retained+entry.retainedBytes()+e.tools.bytes <= e.limit() {
			e.history = append(e.history, entry)
			e.retained += entry.retainedBytes()
		}
	}
	if len(previous) > len(e.history) {
		clear(previous[len(e.history):])
	}
	e.trimGroups()
	if len(e.history) == 0 {
		e.history = nil
	}
	return array.finish(), nil
}

func (e *Encoder) encodeMessage(message Message) ([]byte, error) {
	kind := e.kind
	if message.encoded != nil {
		return message.encoded, nil
	}
	if !connection.UsesResponses(kind) {
		return wireJSON.Marshal(message)
	}
	input, err := responseInput([]Message{message}, kind == connection.OpenAI && !e.functionTools)
	if err != nil || len(input) == 0 {
		return nil, err
	}
	content, err := wireJSON.Marshal(input)
	if err != nil {
		return nil, err
	}
	return content[1 : len(content)-1], nil
}

// Never retain keys for a partly cached multimodal/native group. Those keys
// can otherwise hold an oversized image or tool result through one small DTO.
func (e *Encoder) trimGroups() {
	keep := 0
	for keep < len(e.groups) && e.groups[keep].end() <= len(e.history) {
		keep++
	}
	if keep < len(e.groups) && e.groups[keep].from < len(e.history) {
		from := e.groups[keep].from
		for _, entry := range e.history[from:] {
			e.retained -= entry.retainedBytes()
		}
		clear(e.history[from:])
		e.history = e.history[:from]
	}
	clear(e.groups[keep:])
	e.groups = e.groups[:keep]
	if keep == 0 {
		e.groups = nil
	} else if cap(e.groups) > max(16, keep*2) {
		e.groups = append([]*sourceGroup(nil), e.groups...)
	}
}

func (e encodedMessage) retainedBytes() int {
	return 1024 + len(e.json)
}

func (e encodedMessage) matches(message Message) bool {
	if message.source.group != nil {
		return e.source == message.source
	}
	return e.source.group == nil && e.key == identifyWire(message)
}
