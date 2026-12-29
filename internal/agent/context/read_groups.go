// Purpose: Recognize repeated read selections even when files are regrouped.
// Pattern: Immutable result fingerprints and a temporary index of visible evidence.
// Usage: Projection retains each new item and links exact duplicates to visible results.
// Related: internal/agent/context/evidence.go, internal/agent/run/code_projection.go.
package context

import (
	"crypto/sha256"
	"encoding/json"
	"encoding/json/jsontext"
	"strconv"
	"strings"

	"github.com/keonho-kim/meca/internal/agent/model"
	"github.com/keonho-kim/meca/internal/agent/tool"
)

type readBatch struct {
	items                    []readItem
	locations                []itemLocation
	receipt                  string
	verified                 bool
	array                    bool
	sourcesStart, sourcesEnd int
}
type readItem struct {
	key        [32]byte
	start, end int
}
type itemLocation struct {
	sequence int64
	index    int
}
type readGroup map[[32]byte]itemLocation

// Only inspect the runtime envelope. A script's fields are opaque. Compare
// exact returned JSON as well as the input selection, including line ranges.
// Single reads with a live signature are already handled by linkRead.
func readItems(m *model.Message, body string) *readBatch {
	e := m.Evidence
	if e == nil || len(e.Reads) == 0 || len(e.Writes)+len(e.Checks) != 0 || m.ToolName != "codemode" ||
		m.ResultSequence <= 0 || m.TransientObservation || len(m.Images) > 0 || !m.AcknowledgesInput {
		return nil
	}
	verified := len(e.ReadParts) == len(e.Reads)
	if e.ReadKey != nil && !verified {
		return nil
	}
	d := jsontext.NewDecoder(strings.NewReader(body))
	if t, err := d.ReadToken(); err != nil || t.Kind() != '{' {
		return nil
	}
	batch := &readBatch{verified: verified}
	sources := false
	for d.PeekKind() == '"' {
		k, err := d.ReadToken()
		if err != nil {
			return nil
		}
		switch k.String() {
		case "sources":
			// Mixed scripts can include observations beyond the file reads.
			if t, err := d.ReadToken(); err != nil || t.Kind() != '[' {
				return nil
			}
			batch.sourcesStart = int(d.InputOffset()) - 1
			for range e.Reads {
				if t, err := d.ReadToken(); err != nil || t.Kind() != '"' {
					return nil
				}
			}
			if t, err := d.ReadToken(); err != nil || t.Kind() != ']' {
				return nil
			}
			batch.sourcesEnd = int(d.InputOffset())
			sources = true
		case "result":
			array := d.PeekKind() == '['
			batch.array = array
			if array {
				if _, err := d.ReadToken(); err != nil {
					return nil
				}
			}
			for !array || d.PeekKind() != ']' {
				i := len(batch.items)
				if i >= len(e.Reads) {
					return nil
				}
				raw, err := d.ReadValue()
				if err != nil {
					return nil
				}
				h := sha256.New()
				if verified {
					h.Write(e.ReadParts[i][:])
				} else {
					h.Write([]byte(e.Reads[i]))
				}
				h.Write([]byte{0})
				h.Write(raw)
				var key [32]byte
				h.Sum(key[:0])
				end := int(d.InputOffset())
				batch.items = append(batch.items, readItem{key, end - len(raw), end})
				if !array {
					break
				}
			}
			if array {
				if _, err := d.ReadToken(); err != nil {
					return nil
				}
			}
		default:
			return nil
		}
	}
	if !sources || d.PeekKind() != '}' || len(batch.items) != len(e.Reads) {
		return nil
	}
	return batch
}

// Journal rows without live range signatures are only eligible after the
// model has seen them. Invalidate references when their originals leave view.
func (g readGroup) reuse(b *readBatch, seq int64, full string, consumed bool) string {
	// A current, unverified result must be delivered in full. A restored
	// batch may be factored only after a completed decision consumed it.
	if !b.verified && !consumed {
		return full
	}
	same := b.receipt != ""
	repeated := 0
	for i, item := range b.items {
		loc, ok := g[item.key]
		if ok {
			repeated++
		}
		same = same && b.locations[i] == loc
	}
	if repeated > 0 && !same {
		b.locations = make([]itemLocation, len(b.items))
		for i, item := range b.items {
			b.locations[i] = g[item.key]
		}
		b.receipt = b.describe(seq, full)
	}
	// Only index actual values. No receipt may point through another
	// receipt. Every reference is scoped to this still-visible projection.
	for i, item := range b.items {
		if _, exists := g[item.key]; !exists {
			index := i
			if !b.array {
				index = -1
			}
			g[item.key] = itemLocation{seq, index}
		}
	}
	if repeated > 0 && len(b.receipt) < len(full) {
		return b.receipt
	}
	return full
}

// Keep index and provenance separate from arbitrary user values. JSON
// spans borrow the already checked, redacted script output. Neither the
// stored return nor a later History read is modified.
func (b *readBatch) describe(seq int64, full string) string {
	var out strings.Builder
	out.WriteString(`{"same_items_in":[`)
	for i, loc := range b.locations {
		if i != 0 {
			out.WriteByte(',')
		}
		if loc.sequence == 0 {
			out.WriteString("null")
			continue
		}
		out.WriteByte('"')
		out.WriteString(tool.HistoryRef(loc.sequence))
		out.WriteString(".result")
		if loc.index >= 0 {
			out.WriteByte('[')
			out.WriteString(strconv.Itoa(loc.index))
			out.WriteByte(']')
		}
		out.WriteByte('"')
	}
	out.WriteByte(']')
	opened := false
	for i, item := range b.items {
		if b.locations[i].sequence != 0 {
			continue
		}
		if !opened {
			out.WriteString(`,"new_items":{`)
			opened = true
		} else {
			out.WriteByte(',')
		}
		out.WriteByte('"')
		out.WriteString(strconv.Itoa(i))
		out.WriteString(`":`)
		out.WriteString(full[item.start:item.end])
	}
	if opened {
		out.WriteString(`},"sources":`)
		out.WriteString(full[b.sourcesStart:b.sourcesEnd])
	}
	out.WriteString(`,"saved_result":`)
	ref, _ := json.Marshal(tool.HistoryCall(seq))
	out.Write(ref)
	out.WriteByte('}')
	return out.String()
}
