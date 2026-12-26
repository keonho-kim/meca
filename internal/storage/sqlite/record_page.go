// Purpose: Read small stored-record pages before releasing the connection for payload hydration.
// Pattern: SQLite projection boundary.
// Usage: Timeline, context, tail selection and export read through recordPage.
// Related: internal/storage/sqlite/record_codec.go, internal/storage/sqlite/timeline.go.
package sqlite

import (
	"context"
	"errors"

	diagcatalog "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	faults "github.com/keonho-kim/meca/internal/diagnostics/fault"
	recordcontent "github.com/keonho-kim/meca/internal/storage/content"
	"github.com/keonho-kim/meca/internal/storage/history"
)

func (s *Store) recordPage(ctx context.Context, query string, args ...any) (records []storedRecord, err error) {
	return s.readRecordPage(ctx, false, nil, query, args...)
}

func (s *Store) readRecordPage(ctx context.Context, classifyBrowser bool, last *int64, query string, args ...any) (records []storedRecord, err error) {
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, rows.Close()) }()
	// Scan copies byte slices into caller ownership. Reuse the destinations,
	// never the returned bytes.
	var r storedRecord
	values := []any{&r.sequence, &r.kind, &r.body, &r.refs, &r.size, &r.transientObservation, &r.resultSequence}
	if last != nil {
		values[5] = last
		values = values[:6]
	} else if !classifyBrowser {
		values = values[:5]
	}
	for rows.Next() {
		if err := rows.Scan(values...); err != nil {
			return nil, err
		}
		if r.body == nil {
			return nil, history.ErrReadLimit
		}
		if r.size < 1 || r.size > recordcontent.MaxBytes {
			return nil, faults.Errorf(diagcatalog.SqliteInvalidStoredRecordLength)
		}
		records = append(records, r)
	}
	return records, rows.Err()
}
