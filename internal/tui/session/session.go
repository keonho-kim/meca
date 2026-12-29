// Purpose: Restore the model, conversation, selected paths and configured execution policy.
// Pattern: Session recovery use case.
// Usage: Called before the terminal event loop starts.
// Related: internal/agent/session/recovery/recovery.go, internal/tui/session/app.go.
package session

import (
	runrecord "github.com/keonho-kim/meca/internal/agent/record"
	"github.com/keonho-kim/meca/internal/agent/work"
	"github.com/keonho-kim/meca/internal/policy"
	"github.com/keonho-kim/meca/internal/provider/setup"
)

func (a *app) restore() error {
	var err error
	ctx := a.ctx
	a.team.mode, err = a.opts.Store.ExecutionMode(ctx)
	if err != nil {
		return err
	}
	if a.team.mode == work.Swarm && a.opts.Team != nil {
		if err = a.opts.Team.RestoreBoard(ctx); err != nil {
			return err
		}
		a.team.hud.Sync(a.opts.Team.Assignments())
	}
	a.chat.tokenTotal, err = a.opts.Store.TokenUsage(ctx, a.opts.Session.ID)
	if err != nil {
		return err
	}
	a.compose.inputs, err = a.opts.Store.RecentInputs(ctx, a.opts.Session.ID, 200)
	if err != nil {
		return err
	}
	if err := a.loadHistory(); err != nil {
		return err
	}
	cp, taskErr := a.opts.Store.LatestRun(ctx, a.opts.Session.ID)
	if taskErr != nil {
		return taskErr
	}
	if cp != nil && cp.Status == runrecord.Interrupted {
		a.chat.output.Append(a.language.Format("Interrupted work: %s\nSend a message to inspect the current state and continue.", a.opts.Vault.Redact(cp.Objective)), false)
	}
	a.compose.historyIndex = len(a.compose.inputs)
	a.connection.selection, err = a.opts.Store.Selection(ctx, a.opts.Session.ID)
	if err != nil {
		return err
	}
	a.connection.selection, err = a.opts.Config.Model.Resolve(a.connection.selection)
	if err != nil {
		return err
	}
	if a.connection.selection.Model != "" {
		// The setup worker owns credential I/O so an OS unlock prompt never
		// prevents the terminal event loop from processing cancellation.
		a.startModelSetup(modelSetupRequest{
			connection: a.connection.selection.Connection, model: a.connection.selection.Model,
			defaults: setup.Defaults{ContextLength: a.opts.Config.ContextLength, Thinking: a.opts.Config.Thinking},
			previous: a.connection.selection,
		})
	}
	paths, err := a.opts.Store.FileSelections(ctx, a.opts.Session.ID)
	if err != nil {
		return err
	}
	a.files.browser.Selected = map[string]bool{}
	for _, path := range paths {
		if _, err := a.opts.Files.Reference(a.ctx, policy.System, path); err == nil {
			a.files.browser.Selected[path] = true
		}
	}
	return nil
}
