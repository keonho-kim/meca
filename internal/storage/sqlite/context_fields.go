// Purpose: Hydrate text and call arguments directly into a selected model message.
// Pattern: Typed projection with an unchanged general decoder for unfamiliar paths.
// Usage: contextRecord handles image filtering and shared team provenance first.
// Related: internal/storage/sqlite/message_fields.go, internal/storage/sqlite/block_stream.go.
package sqlite

import (
	"context"
	"strconv"
	"strings"

	json "github.com/goccy/go-json"

	"github.com/keonho-kim/meca/internal/agent/model"
	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	"github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/storage/content"
)

// Caller already reserved the page including its original text sizes.
func (s *Store) contextFields(ctx context.Context, r storedRecord, refs map[string]string, shared map[string]string) (model.Message, bool, error) {
	var m model.Message
	for key := range refs {
		if key != `["content"]` && key != `["reasoning"]` && !strings.HasPrefix(key, `["calls","`) {
			return m, false, nil
		}
	}
	type metadata model.Message
	var view struct {
		metadata
		Content   json.RawMessage `json:"content"`
		Reasoning json.RawMessage `json:"reasoning"`
	}
	if err := json.Unmarshal(r.body, &view); err != nil {
		return m, true, err
	}
	m = model.Message(view.metadata)
	for _, f := range []struct {
		path   string
		raw    json.RawMessage
		target *string
	}{
		{`["content"]`, view.Content, &m.Content}, {`["reasoning"]`, view.Reasoning, &m.Reasoning},
	} {
		ref, found := refs[f.path]
		if !found {
			if f.raw != nil {
				if err := json.Unmarshal(f.raw, f.target); err != nil {
					return m, true, err
				}
			}
			continue
		}
		if string(f.raw) != "null" {
			return m, true, fault.Errorf(diag.ContentInvalidStoredPayloadPlaceholder)
		}
		if text, ok := shared[ref]; ok && f.target == &m.Content {
			*f.target = text
			continue
		}
		text, err := s.loadContextText(ctx, ref)
		if err != nil {
			return m, true, err
		}
		if shared != nil && f.target == &m.Content {
			shared[ref] = text
		}
		*f.target = text
	}
	for key, ref := range refs {
		if !strings.HasPrefix(key, `["calls","`) {
			continue
		}
		var path []string
		if err := json.Unmarshal([]byte(key), &path); err != nil || len(path) != 3 || path[0] != "calls" || path[2] != "arguments" {
			return m, false, nil
		}
		i, err := strconv.Atoi(path[1])
		if err != nil || i < 0 || i >= len(m.Calls) || strconv.Itoa(i) != path[1] || string(m.Calls[i].Arguments) != "null" {
			return m, true, fault.Errorf(diag.ContentInvalidStoredPayloadPath)
		}
		if _, quoted := content.Reference(ref); quoted {
			return m, false, nil
		}
		m.Calls[i].Arguments, err = s.payload(ctx, ref)
		if err != nil {
			return m, true, err
		}
	}
	return m, true, nil
}

func (s *Store) loadContextText(ctx context.Context, ref string) (string, error) {
	id, quoted := content.Reference(ref)
	if _, err := payloadNumber(id); err != nil {
		return "", err
	}
	var codec, size int
	var digest, body []byte
	if err := s.db.QueryRowContext(ctx, "SELECT codec,raw_bytes,body,digest FROM payloads WHERE id=?", id).Scan(&codec, &size, &body, &digest); err != nil {
		return "", err
	}
	return s.restoreText(ctx, codec, size, digest, body, quoted)
}

func (s *Store) restoreText(ctx context.Context, codec, size int, digest, body []byte, quoted bool) (string, error) {
	if codec == blockedPayloadCodec {
		blocks, err := s.openBlocks(ctx, size, digest, body)
		if err != nil {
			return "", err
		}
		if !quoted && !blocks.index.String {
			return "", fault.Errorf(diag.ContentStoredPayloadIntegrityCheckFailed)
		}
		var dst strings.Builder
		if quoted {
			dst.Grow(size)
		} else {
			dst.Grow(blocks.index.TextBytes)
		}
		err = blocks.stream(ctx, quoted, func(part []byte) error { _, err := dst.Write(part); return err })
		if err != nil {
			return "", err
		}
		return dst.String(), nil
	}
	raw, err := s.restorePayload(ctx, codec, size, digest, body)
	if err != nil {
		return "", err
	}
	if quoted {
		return string(raw), nil
	}
	var text string
	err = json.Unmarshal(raw, &text)
	return text, err
}
