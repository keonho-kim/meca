// Purpose: Separate large message fields before encoding the small journal envelope.
// Pattern: Typed projection onto existing content references.
// Usage: packMessage passes unshared history here. Original call ownership stays with the runner.
// Related: internal/storage/sqlite/team_payloads.go, internal/storage/content/pack.go.
package sqlite

import (
	"encoding/hex"
	"encoding/json/jsontext"
	"slices"
	"strconv"
	"strings"

	json "github.com/goccy/go-json"

	"github.com/keonho-kim/meca/internal/agent/model"
	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	"github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/storage/content"
)

type detachedFields struct {
	slots map[string]string
	extra int
}

func (d *detachedFields) add(path, slot string, size int) {
	if d.slots == nil {
		d.slots = make(map[string]string)
	}
	d.slots[path] = slot
	d.extra += size - len("null")
}

func (d *detachedFields) pack(p *journalEncoder, body []byte, shared string, nested bool) ([]byte, map[string]string, error) {
	packed, refs, err := content.Pack(body, shared, func(raw []byte) (string, error) { return p.payload(raw, nested) })
	if refs == nil {
		return packed, d.slots, err
	}
	for path, slot := range d.slots {
		refs[path] = slot
	}
	return packed, refs, err
}

func (p *journalEncoder) packPrivateMessage(m model.Message, shared string, nested bool) ([]byte, map[string]string, int, error) {
	var fields detachedFields
	cloned := false
	for i, call := range m.Calls {
		if len(call.Arguments) <= content.Threshold {
			continue
		}
		if !cloned {
			m.Calls = slices.Clone(m.Calls)
			cloned = true
		}
		if err := fields.detach(p, `["calls","`+strconv.Itoa(i)+`","arguments"]`, &m.Calls[i].Arguments, false); err != nil {
			return nil, nil, 0, err
		}
	}
	var body []byte
	var err error
	if len(m.Content) > content.Threshold || len(m.Reasoning) > content.Threshold {
		type metadata model.Message
		envelope := struct {
			metadata
			Content   any `json:"content"`
			Reasoning any `json:"reasoning,omitempty"`
		}{metadata: metadata(m)}
		envelope.Content, err = fields.text(p, `["content"]`, m.Content, nested)
		if err != nil {
			return nil, nil, 0, err
		}
		if m.Reasoning != "" {
			envelope.Reasoning, err = fields.text(p, `["reasoning"]`, m.Reasoning, false)
			if err != nil {
				return nil, nil, 0, err
			}
		}
		body, err = json.MarshalWithOption(envelope, json.DisableHTMLEscape())
	} else {
		body, err = json.MarshalWithOption(m, json.DisableHTMLEscape())
	}
	if err != nil {
		return nil, nil, 0, err
	}
	size := len(body) + fields.extra
	if size > content.MaxBytes {
		return nil, nil, 0, fault.Errorf(diag.ModelMessageExceedsSizeLimits)
	}
	packed, refs, err := fields.pack(p, body, shared, nested)
	return packed, refs, size, err
}

func (d *detachedFields) detach(p *journalEncoder, path string, raw *json.RawMessage, nested bool) error {
	if len(*raw) <= content.Threshold {
		return nil
	}
	// A Code Mode event and its paired message can share the very same JSON.
	if p.lastQuoted && p.lastPayload != nil && string(*raw) == p.lastText {
		d.add(path, strconv.Itoa(len(p.referenced)), len(*raw))
		p.referenced = append(p.referenced, p.lastPayload)
		*raw = json.RawMessage("null")
		return nil
	}
	slot, err := p.payload(*raw, nested)
	if err != nil {
		return err
	}
	d.add(path, slot, len(*raw))
	*raw = json.RawMessage("null")
	return nil
}

// Detach directly from the original field. JSON-valued text can reuse the
// unquoted tool payload while its envelope retains the exact string size.
func (d *detachedFields) text(p *journalEncoder, path, text string, nested bool) (any, error) {
	if len(text) <= content.Threshold {
		return text, nil
	}
	slot, size, err := p.textPayload(text, nested)
	if err != nil {
		return nil, err
	}
	d.add(path, slot, size)
	return json.RawMessage("null"), nil
}

func (p *journalEncoder) textPayload(text string, nested bool) (string, int, error) {
	if text == p.lastText && p.lastPayload != nil {
		slot := strconv.Itoa(len(p.referenced))
		p.referenced = append(p.referenced, p.lastPayload)
		if p.lastQuoted {
			slot = content.StringReference(slot)
		}
		return slot, p.lastSize, nil
	}
	trimmed := strings.TrimSpace(text)
	quoted := len(trimmed) > 0 && (trimmed[0] == '{' || trimmed[0] == '[') && json.Valid([]byte(text))
	var size int
	var slot string
	var err error
	if len(text) >= content.BlockThreshold {
		blocks := &stagedBlocks{stage: p.stage}
		var put func(int, []byte) error
		if !quoted {
			put = blocks.put
		}
		index, e := p.store.codec.WriteText(p.ctx, text, put)
		if e != nil {
			return "", 0, e
		}
		size = index.RawBytes
		if !quoted {
			id := hex.EncodeToString(index.Digest[:])
			slot = strconv.Itoa(len(p.referenced))
			value := &preparedPayload{storedValue: storedValue{id: id, codec: blockedPayloadCodec, size: size, body: index.Marshal(), blocks: blocks}, digest: index.Digest[:]}
			p.referenced = append(p.referenced, value)
			p.retained += len(value.body) + blocks.memory
		} else {
			slot, err = p.payload([]byte(text), nested)
		}
	} else {
		raw, _ := jsontext.AppendQuote(make([]byte, 0, len(text)+2), text)
		size = len(raw)
		if quoted {
			raw = append(raw[:0], text...)
		}
		slot, err = p.payload(raw, nested)
	}
	if err != nil {
		return "", 0, err
	}
	p.lastText, p.lastPayload, p.lastSize, p.lastQuoted = text, p.referenced[len(p.referenced)-1], size, quoted
	if quoted {
		slot = content.StringReference(slot)
	}
	return slot, size, nil
}
