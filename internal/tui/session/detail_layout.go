// Purpose: Prepare one visible cold original through the existing exclusive detail worker slot.
// Pattern: Owned calculation worker with immutable input and event-loop result admission.
// Usage: loadToolDetail selects layout work before storage hydration; shutdown joins both paths.
// Related: internal/tui/session/tool_details.go, internal/tui/viewport/layout_request.go.
package session

import (
	"context"

	"github.com/keonho-kim/meca/internal/processmemory"
	"github.com/keonho-kim/meca/internal/tui/viewport"
)

func (a *app) loadDetailLayout(request viewport.LayoutRequest) {
	ctx, cancel := context.WithCancel(a.ctx)
	a.chat.details = detailRead{cancel: cancel, layout: &request}
	result := detailResult{revision: a.chat.historyRevision}
	a.workers.Go(func() {
		defer cancel()
		result.memory = processmemory.NewPayloadLease()
		result.err = result.memory.Resize(4*max(terminalDetailReadBytes, request.SourceBytes()) + terminalDetailDisplayBytes)
		var prepared viewport.PreparedLayout
		if result.err == nil {
			prepared, result.err = request.Prepare(ctx)
		}
		result.layout = &prepared
		if a.post(a.ctx, notice{Detail: &result}) != nil {
			result.close()
		}
	})
}
