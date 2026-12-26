// Purpose: Hydrate text and call arguments directly into a selected model message.
// Pattern: Typed projection with an unchanged general decoder for unfamiliar paths.
// Usage: Context and compaction share placeholder checks and page-local content.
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
func (s *Store) contextFields(ctx context.Context, body []byte, refs map[string]string, shared map[string]string) (model.Message, bool, error) {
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
	if err := json.Unmarshal(body, &view); err != nil {
		return m, true, err
	}
	m = model.Message(view.metadata)
	var err error
	m.Content, err = s.contextText(ctx, refs, `["content"]`, view.Content, shared)
	if err != nil {
		return m, true, err
	}
	m.Reasoning, err = s.contextText(ctx, refs, `["reasoning"]`, view.Reasoning, nil)
	if err != nil {
		return m, true, err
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

func (s *Store) contextText(ctx context.Context, refs map[string]string, key string, raw json.RawMessage, shared map[string]string) (string, error) {
	ref, found := refs[key]
	if !found {
		if raw == nil {
			return "", nil
		}
		var text string
		err := json.Unmarshal(raw, &text)
		return text, err
	}
	if string(raw) != "null" {
		return "", fault.Errorf(diag.ContentInvalidStoredPayloadPlaceholder)
	}
	if text, ok := shared[ref]; ok {
		return text, nil
	}
	text, err := s.loadContextText(ctx, ref)
	if err == nil && shared != nil {
		shared[ref] = text
	}
	return text, err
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
