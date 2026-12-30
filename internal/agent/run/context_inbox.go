// Purpose: Admit ordered collaboration observations with an atomic durable receive cursor.
// Pattern: Optional input boundary for cooperative sessions.
// Usage: Team supplies PollContext; ordinary runs incur no repository calls here.
// Related: internal/agent/run/loop.go, internal/storage/sqlite/commit.go.
package run

import (
	"context"

	modelapi "github.com/keonho-kim/meca/internal/agent/model"
	runrecord "github.com/keonho-kim/meca/internal/agent/record"
	diagcatalog "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	faults "github.com/keonho-kim/meca/internal/diagnostics/fault"
)

type ContextBatch struct {
	Messages     []modelapi.Message
	Cursor       int64
	UserSequence int64
	// Objective is the latest user-authored instruction admitted by the inbox.
	Objective  string
	Reconsider bool
}

type contextJournal interface {
	CommitContext(context.Context, string, []runrecord.Entry, int64) error
}

// admitContext preserves all received content and returns only whether another decision is needed.
func (s *execution) admitContext(ctx context.Context, answer string) (bool, error) {
	if s.runner.PollContext == nil {
		return false, nil
	}
	batch, err := s.runner.PollContext(ctx, answer)
	if err != nil {
		return false, err
	}
	if batch.UserSequence < 0 || batch.Objective != "" && batch.UserSequence == 0 {
		return false, faults.Errorf(diagcatalog.RunUserContextRequiresItsCommittedPublicSequence)
	}
	if batch.UserSequence > s.userSequence {
		if err := s.sealDraft(ctx); err != nil {
			return false, err
		}
	}
	if batch.Cursor == 0 {
		s.observeUserSequence(batch.UserSequence)
		return batch.Reconsider, nil
	}
	journal, ok := s.runner.Journal.(contextJournal)
	if !ok {
		return false, faults.Errorf(diagcatalog.RunCooperativeContextRequiresAnAtomicReceiveCursor)
	}
	if len(batch.Messages) != 0 {
		if err := s.reserveContext(s.context.historyBytes + contextMessageBytes(batch.Messages)); err != nil {
			return false, err
		}
	}
	entries := make([]runrecord.Entry, len(batch.Messages))
	for i := range batch.Messages {
		message := &batch.Messages[i]
		clean := s.runner.Redact(message.Content)
		if clean != message.Content {
			// A sanitized local observation must not reference different original bytes.
			message.ID += "#local"
			if message.Source != nil {
				local := *message.Source
				local.Sequence = 0
				local.Session = ""
				message.Source = &local
			}
		}
		message.Content = clean
		message.ModelID, message.ProviderID = s.runner.Model, s.runner.Provider
		if err := message.Check(); err != nil {
			return false, err
		}
		entries[i].Message = message
	}
	if err := journal.CommitContext(ctx, s.runner.Session, entries, batch.Cursor); err != nil {
		return false, err
	}
	s.context.historyBytes += contextMessageBytes(batch.Messages)
	s.context.messages = append(s.context.messages, batch.Messages...)
	s.observeUserSequence(batch.UserSequence)
	if batch.Objective != "" {
		if err := s.activateInstruction(ctx, batch.Objective, ""); err != nil {
			return false, err
		}
	}
	return batch.Reconsider || batch.Objective != "", nil
}

func (s *execution) observeUserSequence(sequence int64) {
	if sequence > s.userSequence {
		s.userSequence = sequence
		s.instructionRevision++
	}
}
