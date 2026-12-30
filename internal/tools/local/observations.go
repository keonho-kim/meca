// Purpose: Release private observations and expose unread cursors for the active run.
// Pattern: Lifecycle composition over the browser tool session.
// Usage: The agent restores cursors after compaction and clears them at completion.
// Related: internal/tools/local/browser.go, internal/tools/local/webfetch.go.
package local

import (
	"context"
	"errors"
	"os"
	"path/filepath"

	toolapi "github.com/keonho-kim/meca/internal/agent/tool"
)

func (e *Executor) EndObservations(ctx context.Context) error {
	e.lastRead.Store(nil)
	var err error
	if e.browser != nil {
		err = e.browser.Close(ctx)
	}
	if session := e.desktop.Load(); session != nil {
		err = errors.Join(err, session.Close(ctx))
	}
	if e.artifacts != "" {
		err = errors.Join(err, os.RemoveAll(filepath.Join(e.artifacts, "scratch")))
	}
	return err
}

func (e *Executor) ObservationCursors(ctx context.Context) ([]toolapi.ObservationCursor, error) {
	if e.browser == nil {
		return nil, nil
	}
	return e.browser.Cursors(ctx)
}
