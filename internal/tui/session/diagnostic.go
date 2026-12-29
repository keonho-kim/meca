// Purpose: Run model generation diagnostics only after an explicit user selection.
// Pattern: Cancellable presentation worker.
// Usage: !model offers the connection diagnostic separately from connecting and choosing effort.
// Related: internal/provider/diagnostic/check.go, internal/tui/session/menus.go.
package session

import (
	"context"

	"github.com/keonho-kim/meca/internal/provider/diagnostic"
)

func (a *app) diagnoseModel() {
	if a.work.state.active() || a.connection.client == nil {
		a.status = a.language.Text("Select a model and finish the current task before diagnostics")
		return
	}
	ctx, cancel := context.WithCancel(a.ctx)
	a.work.cancel = cancel
	a.work.state = workerSetup
	a.startElapsed()
	if a.connection.modelForm == nil {
		a.page = "chat"
	}
	a.status = a.language.Text("Checking model connection")
	a.connection.setupRevision++
	revision := a.connection.setupRevision
	client, selection, settings := a.connection.client, a.connection.selection, a.opts.Config.InferenceSettings()
	a.workers.Add(1)
	go func() {
		defer a.workers.Done()
		defer cancel()
		_, err := diagnostic.Check(ctx, client, selection, &settings)
		if err == nil && selection.Effort() != "" {
			err = diagnostic.Effort(ctx, client, selection.Model, selection.Effort(), &settings)
		}
		a.post(a.ctx, notice{Done: true, SetupRevision: revision, Diagnostic: true, Err: err})
	}()
}
