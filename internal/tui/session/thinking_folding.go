// Purpose: Toggle reasoning folding and persist the latest choice without blocking input.
// Pattern: Event-loop preference with nonfatal save status and one joined persistence worker.
// Usage: Ctrl+G applies presentation immediately; loop and shutdown drain pending saves.
// Related: internal/tui/session/keys.go, internal/tui/session/event_loop.go, internal/config/update.go.
package session

import (
	"context"
	"time"

	"github.com/keonho-kim/meca/internal/agent/work"
	"github.com/keonho-kim/meca/internal/config"
	"github.com/keonho-kim/meca/internal/tui/view"
)

type thinkingSaveResult struct {
	enabled bool
	err     error
}

type thinkingPreferenceSave struct {
	done   <-chan thinkingSaveResult
	failed bool
}

func (a *app) canToggleThinking() bool {
	return a.focus().composer() && (a.team.mode != work.Team)
}

func (a *app) thinkingShortcut() view.Shortcut {
	label := "Fold thinking: OFF"
	if a.chat.output.AutoCollapseThinking {
		label = "Fold thinking: ON"
	}
	if a.thinkingSave.failed {
		label += " · not saved"
	}
	return view.Shortcut{Key: "Ctrl+G", Label: label}
}

func (a *app) toggleThinking() {
	a.clearSelection()
	a.chat.output.SetThinkingCollapsed(!a.chat.output.AutoCollapseThinking)
	a.opts.Config.UI.AutoCollapseThinking = a.chat.output.AutoCollapseThinking
	a.startThinkingSave()
	a.stopNotice = a.language.Text(a.thinkingShortcut().Label)
}

func (a *app) startThinkingSave() {
	if a.thinkingSave.done != nil {
		return
	}
	enabled, update := a.chat.output.AutoCollapseThinking, a.opts.UpdateConfig
	done := make(chan thinkingSaveResult, 1)
	a.thinkingSave.done, a.thinkingSave.failed = done, false
	// A final choice still commits on normal exit. Bound lock waiting and join
	// this worker; only the newest queued choice needs another write.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(a.ctx), 2*time.Second)
	a.workers.Go(func() {
		defer cancel()
		_, err := update(ctx, func(next *config.Config) {
			next.UI.AutoCollapseThinking = enabled
		})
		done <- thinkingSaveResult{enabled: enabled, err: err}
	})
}

func (a *app) receiveThinkingSave(result thinkingSaveResult) {
	// Saving a view preference must not turn a requested exit or new
	// conversation into a failed session. Keep the failure visible locally.
	a.thinkingSave.done, a.thinkingSave.failed = nil, result.err != nil
	if result.enabled != a.chat.output.AutoCollapseThinking {
		a.startThinkingSave()
		return
	}
	if result.err != nil {
		a.fail(result.err)
		a.stopNotice = a.language.Text("Could not save Thinking folding preference: ") + a.opts.Vault.Redact(result.err.Error())
	}
}
