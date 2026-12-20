// Purpose: Reopen a committed child answer only for a dependent assignment.
// Pattern: Scoped read lease over the existing verified original reader.
// Usage: A Swarm receiver presents the reference returned at journal commit.
// Related: internal/storage/sqlite/original.go, internal/commands/teamrequest/handoff.go.
package sqlite

import (
	"context"
	"errors"
	"io"

	"github.com/keonho-kim/meca/internal/agent/record"
	"github.com/keonho-kim/meca/internal/processmemory"
	"github.com/keonho-kim/meca/internal/storage/history"
)

func (s *Store) StreamSwarmReport(ctx context.Context, ref record.MessageReference, out io.Writer) (err error) {
	catalog, err := s.teamSessions()
	if err != nil {
		return err
	}
	child, err := catalog.OpenRead(ctx, s.session.ProjectRoot, ref.Session)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, child.Close()) }()
	lease := processmemory.NewPayloadLease()
	defer lease.Close()
	original, ok, err := child.OpenOriginal(ctx, history.OriginalSource{HistorySequence: ref.Sequence, Field: history.OriginalText}, lease.Resize)
	if err != nil {
		return err
	}
	if !ok {
		return history.ErrNotFound
	}
	defer func() { err = errors.Join(err, original.Close()) }()
	return original.Stream(ctx, func(data []byte) error { _, err := out.Write(data); return err })
}
