// Purpose: Commit ordered message/event groups at one explicit durability boundary.
// Pattern: SQLite transaction adapter.
// Usage: Runtime groups records before effects or after observations; single-write APIs use the same path.
// Related: internal/storage/sqlite/messages.go, internal/storage/sqlite/events.go, internal/agent/run/journal.go.
package sqlite

import (
	"context"
	"errors"
	"time"

	"github.com/keonho-kim/meca/internal/agent/channel"
	runrecord "github.com/keonho-kim/meca/internal/agent/record"
	"github.com/keonho-kim/meca/internal/diagnostics"
	diagcatalog "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	faults "github.com/keonho-kim/meca/internal/diagnostics/fault"
)

func (s *Store) Commit(ctx context.Context, session string, records []runrecord.Entry) error {
	if err := s.checkSession(session); err != nil {
		return err
	}
	if len(records) == 0 {
		return faults.Errorf(diagcatalog.SqliteJournalGroupMustNotBeEmpty)
	}
	if err := s.commit(ctx, session, records, 0, nil); err != nil {
		return err
	}
	return s.publishEvidence(ctx, records)
}

func (s *Store) CommitContext(ctx context.Context, session string, records []runrecord.Entry, cursor int64) error {
	if err := s.checkSession(session); err != nil {
		return err
	}
	if cursor < 1 {
		return faults.Errorf(diagcatalog.SqliteInvalidContextCursor)
	}
	return s.commit(ctx, session, records, cursor, nil)
}

type journalReceipt struct {
	event, timeline int64
	public          *channel.Message
	visible         []int64
}

func (s *Store) commit(ctx context.Context, session string, records []runrecord.Entry, cursor int64, receipt *journalReceipt) (resultErr error) {
	started := time.Now()
	defer func() {
		elapsed := time.Since(started).Milliseconds()
		if resultErr != nil {
			diagnostics.Log(ctx, diagcatalog.StorageCommitFailed, "component", "storage", "session_id", session, "duration_ms", elapsed, "error_code", diagnostics.Code(resultErr))
		} else if elapsed >= 100 {
			diagnostics.Log(ctx, diagcatalog.StorageCommitSlow, "component", "storage", "session_id", session, "duration_ms", elapsed)
		} else {
			diagnostics.Log(ctx, diagcatalog.StorageCommitted, "component", "storage", "session_id", session, "duration_ms", elapsed, "count", len(records))
		}
	}()
	if err := checkJournal(ctx, records); err != nil {
		return err
	}
	release, err := reserveJournal(ctx, records)
	if err != nil {
		return err
	}
	defer release()
	var stage blockStage
	defer stage.Close()
	prepared, err := s.prepareJournal(ctx, records, &stage)
	if err != nil {
		return err
	}
	if receipt == nil {
		receipt = &journalReceipt{}
	}
	waitStarted := time.Now()
	tx, releaseWrite, err := s.beginWrite(ctx)
	if waited := time.Since(waitStarted).Milliseconds(); waited >= 100 {
		diagnostics.Log(ctx, diagcatalog.StorageWriterWait, "component", "storage", "session_id", session, "duration_ms", waited)
	}
	if err != nil {
		return err
	}
	defer releaseWrite()
	now := time.Now().UTC().Format(time.RFC3339Nano)
	var firstUser *string
	var sequences []int64
	hasMessage := false
	for index, record := range records {
		var value preparedRecord
		if index < len(prepared) {
			value = prepared[index]
			prepared[index] = preparedRecord{}
		} else {
			encoder := journalEncoder{store: s, ctx: ctx, lookup: tx, stage: &stage}
			value, err = encoder.prepare(record)
			if err != nil {
				return errors.Join(err, tx.Rollback())
			}
		}
		if record.ChannelCursor > 0 {
			if _, err = tx.ExecContext(ctx, "INSERT INTO channel_cursor VALUES(1,?) ON CONFLICT(id) DO UPDATE SET position=excluded.position WHERE position<excluded.position", record.ChannelCursor); err != nil {
				return errors.Join(err, tx.Rollback())
			}
		}
		previousEvent := receipt.event
		if err := value.write(ctx, s, tx, session, now, receipt); err != nil {
			return errors.Join(err, tx.Rollback())
		}
		if p := record.Board; p != nil {
			p.Source = receipt.event
			if record.Message != nil {
				p.Source = receipt.timeline
			}
			// In a child the local index is the durable, reference-only
			// delivery queue. The root owns the searchable index.
			if p.Source > 0 {
				if _, err := insertPost(ctx, tx, *p); err != nil {
					return errors.Join(err, tx.Rollback())
				}
			}
		}
		var seq int64
		if record.Receipt != nil && receipt.event > previousEvent {
			seq = receipt.event
		}
		if record.MessageReceipt != nil && value.streamText {
			seq = receipt.timeline
		}
		if seq > 0 || record.MessageReceipt != nil {
			if sequences == nil {
				sequences = make([]int64, len(records))
			}
			sequences[index] = seq
		}
		if record.Message != nil {
			hasMessage = true
			if firstUser == nil && record.Message.Role == "user" {
				summary := conversationSummary(record.Message.Content)
				firstUser = &summary
			}
		}
	}
	if err := writeVisibleRows(ctx, tx, receipt.visible); err != nil {
		return errors.Join(err, tx.Rollback())
	}
	if receipt.public != nil {
		if err := s.writePublicSnapshot(ctx, tx, receipt.public, receipt.timeline); err != nil {
			return errors.Join(err, tx.Rollback())
		}
	}
	if hasMessage {
		if _, err := tx.ExecContext(ctx, "UPDATE sessions SET updated_at=?,summary=COALESCE(summary,?) WHERE id=?", now, firstUser, session); err != nil {
			return errors.Join(err, tx.Rollback())
		}
	}
	if cursor > 0 {
		if _, err := tx.ExecContext(ctx, "UPDATE sessions SET context_cursor=MAX(context_cursor,?) WHERE id=?", cursor, session); err != nil {
			return errors.Join(err, tx.Rollback())
		}
	}
	if err := tx.Commit(); err != nil {
		return faults.New(diagcatalog.PersistenceFailed, diagcatalog.WrappedCause, err)
	}
	for i, seq := range sequences {
		entry := records[i]
		if entry.Receipt != nil && seq > 0 {
			*entry.Receipt = runrecord.EventReference{Session: session, Sequence: seq}
		}
		if entry.MessageReceipt != nil {
			*entry.MessageReceipt = runrecord.MessageReference{}
			if seq > 0 {
				*entry.MessageReceipt = runrecord.MessageReference{Session: session, Sequence: seq}
			}
		}
	}
	for old := s.latestEvent.Load(); receipt.event > old; old = s.latestEvent.Load() {
		if s.latestEvent.CompareAndSwap(old, receipt.event) {
			break
		}
	}
	return nil
}
