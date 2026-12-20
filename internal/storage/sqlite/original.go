// Purpose: Open one original narrative or tool field as verified blocks with a caller-owned read lease.
// Pattern: Selective SQLite read adapter.
// Usage: TUI and server detail readers select fields before restoring large payloads.
// Related: internal/storage/history/original.go, internal/storage/sqlite/payload_blocks.go.
package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"

	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	"github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/storage/content"
	"github.com/keonho-kim/meca/internal/storage/history"
)

func (s *Store) OpenOriginal(ctx context.Context, request history.OriginalSource, reserve func(int) error) (original history.Original, supported bool, err error) {
	if request.Tool.Sequence < 0 || request.HistorySequence < 0 || (request.Tool.Sequence > 0) == (request.HistorySequence > 0) {
		return original, false, fault.New(diag.InvalidArgument, diag.ServerChooseExactlyOneValidDetailReference)
	}
	if request.Tool.Sequence > 0 && request.Tool.Session == "" {
		request.Tool.Session = s.session.ID
	}
	page := &teamPage{parent: s}
	defer func() {
		if !supported {
			err = errors.Join(err, page.close())
		}
	}()
	source := s
	if request.Tool.Sequence > 0 && request.Tool.Session != s.session.ID {
		source, err = page.source(ctx, request.Tool.Session)
		if err != nil {
			return original, false, err
		}
	}
	body, refs, message, err := source.originalEnvelope(ctx, request, reserve)
	if err != nil {
		return original, false, err
	}
	if body == nil {
		return original, false, nil
	}
	path := []string{"text"}
	switch request.Field {
	case history.OriginalText:
		if message {
			path = []string{"content"}
		}
	case history.OriginalThinking:
		if message {
			return original, false, nil
		}
		path = []string{"thinking"}
	case history.OriginalArguments:
		if message {
			return original, false, nil
		}
		path = []string{"call", "arguments"}
	case history.OriginalOutput:
		if message {
			return original, false, nil
		}
		path = []string{"output"}
	case history.OriginalChanges:
		if message {
			return original, false, nil
		}
		path = []string{"change_preview"}
	default:
		return original, false, fault.New(diag.InvalidArgument, diag.ServerChooseExactlyOneValidDetailReference)
	}
	var references map[string]string
	if err := json.Unmarshal(refs, &references); err != nil {
		return original, false, err
	}
	encoded, _ := json.Marshal(path)
	reference := references[string(encoded)]
	if reference == "" {
		return original, false, nil
	}
	value := json.RawMessage(body)
	for _, key := range path {
		var fields map[string]json.RawMessage
		if err := json.Unmarshal(value, &fields); err != nil {
			return original, false, err
		}
		value = fields[key]
	}
	if string(value) != "null" {
		return original, false, fault.Errorf(diag.ContentInvalidStoredContentPlaceholder)
	}
	id, quoted := content.Reference(reference)
	jsonValue := request.Field == history.OriginalArguments || request.Field == history.OriginalOutput
	if jsonValue && quoted {
		return original, false, nil
	}
	var kind int
	if err := source.db.QueryRowContext(ctx, "SELECT codec FROM payloads WHERE id=?", id).Scan(&kind); err != nil {
		return original, false, err
	}
	if kind == composedPayloadCodec {
		original, err = source.composedOriginal(ctx, id, jsonValue || quoted, jsonValue, reserve)
		if err != nil {
			return original, false, err
		}
		original.Close = page.close
		return original, true, nil
	}
	if kind != blockedPayloadCodec {
		return original, false, nil
	}
	payload, err := source.blockMetadata(ctx, id, reserve)
	if err != nil {
		return original, false, err
	}
	raw := jsonValue || quoted
	original = history.Original{JSON: jsonValue, Close: page.close}
	if jsonValue && !payload.index.String {
		original.Index = payload.identity
		original.ReadAt = func(ctx context.Context, b []byte, off int64) (int, error) { return payload.readAt(ctx, b, off, true) }
	}
	original.Stream = func(ctx context.Context, emit func([]byte) error) error {
		return payload.stream(ctx, raw, emit)
	}
	return original, true, nil
}

func (s *Store) originalEnvelope(ctx context.Context, request history.OriginalSource, reserve func(int) error) (body, refs []byte, message bool, err error) {
	var kind string
	var size int
	if request.Tool.Sequence > 0 {
		err = s.db.QueryRowContext(ctx, "SELECT length(body)+length(refs) FROM tool_events WHERE sequence=?", request.Tool.Sequence).Scan(&size)
	} else {
		err = s.db.QueryRowContext(ctx, `SELECT length(COALESCE(m.body,e.body))+length(COALESCE(m.refs,e.refs))
FROM timeline t LEFT JOIN messages m ON t.kind='message' AND m.sequence=t.source_sequence
LEFT JOIN tool_events e ON t.kind='event' AND e.sequence=t.source_sequence WHERE t.sequence=?`, request.HistorySequence).Scan(&size)
	}
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil, false, history.ErrNotFound
	}
	if err != nil {
		return nil, nil, false, err
	}
	if size > 1<<20 {
		return nil, nil, false, nil
	}
	if reserve != nil {
		if err := reserve(3 * size); err != nil {
			return nil, nil, false, err
		}
	}
	if request.Tool.Sequence > 0 {
		err = s.db.QueryRowContext(ctx, "SELECT body,refs FROM tool_events WHERE sequence=? AND length(body)+length(refs)=?", request.Tool.Sequence, size).Scan(&body, &refs)
	} else if request.HistorySequence > 0 {
		err = s.db.QueryRowContext(ctx, `SELECT t.kind,COALESCE(m.body,e.body),COALESCE(m.refs,e.refs)
FROM timeline t LEFT JOIN messages m ON t.kind='message' AND m.sequence=t.source_sequence
LEFT JOIN tool_events e ON t.kind='event' AND e.sequence=t.source_sequence WHERE t.sequence=? AND length(COALESCE(m.body,e.body))+length(COALESCE(m.refs,e.refs))=?`, request.HistorySequence, size).Scan(&kind, &body, &refs)
		message = kind == "message"
	} else {
		return nil, nil, false, fault.New(diag.InvalidArgument, diag.ServerChooseExactlyOneValidDetailReference)
	}
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil, false, history.ErrNotFound
	}
	return body, refs, message, err
}

var _ history.OriginalReader = (*Store)(nil)
