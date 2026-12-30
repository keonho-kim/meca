// Purpose: Read and rewrite project file selections without restoring conversation runtimes.
// Pattern: Workspace-scoped repository over existing session databases.
// Usage: Server file operations update affected conversations with one bounded handle at a time.
// Related: internal/storage/sqlite/files.go, internal/storage/sqlite/file_selection_changes.go.
package sqlite

import (
	"context"
	"errors"
	"os"
	"strings"

	sessionstate "github.com/keonho-kim/meca/internal/storage/session"
)

type ProjectReferences struct {
	Sessions *Sessions
	Project  string
}

func (r ProjectReferences) List(ctx context.Context, session string) (paths []string, resultErr error) {
	store, err := r.Sessions.OpenRead(ctx, r.Project, session)
	if err != nil {
		return nil, err
	}
	defer func() { resultErr = errors.Join(resultErr, store.Close()) }()
	return store.FileSelections(ctx, session)
}

func (r ProjectReferences) edit(ctx context.Context, session string, change func(*Store) error) (resultErr error) {
	store, err := r.Sessions.Open(ctx, r.Project, session)
	if err != nil {
		return err
	}
	defer func() { resultErr = errors.Join(resultErr, store.Close()) }()
	return change(store)
}

func (r ProjectReferences) Select(ctx context.Context, session, path string, selected bool) error {
	return r.edit(ctx, session, func(s *Store) error { return s.SelectFile(ctx, session, path, selected) })
}

func (r ProjectReferences) Rewrite(ctx context.Context, transform func(context.Context, string) (string, error), changed func(string, []string)) error {
	directory, err := r.Sessions.existingProject(r.Project)
	if err != nil || directory == "" {
		return err
	}
	// Unrelated or malformed filenames are not selection targets.
	return walkDirectory(ctx, directory, func(entry os.DirEntry) error {
		session, ok := strings.CutSuffix(entry.Name(), ".db")
		if !ok || !sessionstate.ValidID(session) {
			return nil
		}
		err := r.edit(ctx, session, func(store *Store) error {
			return store.rewriteSelections(ctx, session, transform, changed)
		})
		if errors.Is(err, sessionstate.ErrNotFound) {
			return nil
		}
		return err
	})
}
