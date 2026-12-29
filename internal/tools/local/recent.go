// Purpose: Share the latest immutable masked page among peers of a single Team.
// Pattern: Request-owned publication of a verified selection.
// Usage: Each peer still opens the file and checks access, identity and redaction.
// Related: internal/tools/local/inspection.go, internal/commands/teamrequest/request.go.
package local

import (
	"context"
	"sync/atomic"
)

type readSelection struct {
	path, revision    string
	first, last, mask int
}
type recentFile struct {
	key  readSelection
	page filePage
}
type teamReadKey struct{}

// WithTeamReads belongs to one project and one redactor. The published
// pointer does not own a second copy of any participant's file content.
func WithTeamReads(ctx context.Context) context.Context {
	return context.WithValue(ctx, teamReadKey{}, new(atomic.Pointer[recentFile]))
}
func (e *Executor) recent(ctx context.Context, key readSelection) *recentFile {
	if p := e.lastRead.Load(); p != nil && p.key == key {
		return p
	}
	if slot, _ := ctx.Value(teamReadKey{}).(*atomic.Pointer[recentFile]); slot != nil {
		if p := slot.Load(); p != nil && p.key == key {
			e.lastRead.Store(p)
			return p
		}
	}
	return nil
}
func (e *Executor) publishRead(ctx context.Context, entry *recentFile) {
	e.lastRead.Store(entry)
	if slot, _ := ctx.Value(teamReadKey{}).(*atomic.Pointer[recentFile]); slot != nil {
		slot.Store(entry)
	}
}
