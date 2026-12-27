// Purpose: Serve pages and optional actions over a picker-owned catalog snapshot.
// Pattern: Scoped presentation data source.
// Usage: cmd/meca supplies the initial project and optional all-projects query.
// Related: internal/tui/startup/resume.go, cmd/meca/selection.go.
package startup

import (
	"context"
	diagcatalog "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	faults "github.com/keonho-kim/meca/internal/diagnostics/fault"
	sessionstate "github.com/keonho-kim/meca/internal/storage/session"
)

type Conversations func(context.Context, int, int) ([]sessionstate.Conversation, error)

// Pages retains one picker-owned snapshot and serves pages without further I/O.
func Pages(snapshot []sessionstate.Conversation) Conversations {
	return func(ctx context.Context, offset, limit int) ([]sessionstate.Conversation, error) {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if offset < 0 || limit < 1 || limit > 100 {
			return nil, faults.Errorf(diagcatalog.StartupInvalidConversationPage)
		}
		start := min(offset, len(snapshot))
		return snapshot[start : start+min(limit, len(snapshot)-start)], nil
	}
}

// Catalog contains the operations available in the interactive picker.
type Catalog struct {
	Scope  func(context.Context, bool) (Conversations, error)
	Branch func(context.Context, sessionstate.Conversation, int) (sessionstate.Session, error)
	Find   func(context.Context, string) ([]sessionstate.Conversation, error)
	Save   func(context.Context, sessionstate.Conversation) error
}
