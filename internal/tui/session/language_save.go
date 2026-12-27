// Purpose: Save the terminal language and prepare localized history outside the input loop.
// Pattern: Joined worker with event-loop-only adoption.
// Usage: The session panel starts the save and the session event loop applies its result.
// Related: internal/tui/session/events.go, internal/tui/session/language.go, internal/commands/settings/language.go.
package session

import (
	"context"
	"errors"

	"github.com/keonho-kim/meca/internal/commands/settings"
	"github.com/keonho-kim/meca/internal/config"
	"github.com/keonho-kim/meca/internal/tui/locale"
)

type languageSaveResult struct {
	config   *config.Config
	language locale.Language
	history  *historyPage
	err      error
}

func (a *app) saveLanguage(value config.Language) {
	ctx, cancel := context.WithCancel(a.ctx)
	a.work.cancel, a.work.state = cancel, workerSetup
	a.status = ""
	a.startElapsed()
	current, update := a.opts.Config, a.opts.UpdateConfig
	store, id, redact := a.opts.Store, a.opts.Session.ID, a.opts.Vault.Redact
	a.workers.Add(1)
	go func() {
		defer a.workers.Done()
		defer cancel()
		next, err := settings.Language(ctx, current, value, update)
		result := languageSaveResult{err: err}
		if err == nil {
			// A committed preference is adopted even if cancellation or a later
			// history read fails. Retrying must not pretend the write never occurred.
			result.config = &next
			result.language = locale.Resolve(ctx, next.Language)
			result.history, result.err = readLocalizedHistory(ctx, store, id, result.language, redact)
		}
		_ = a.post(a.ctx, notice{LanguageSave: &result})
	}()
}

func (a *app) receiveLanguageSave(result *languageSaveResult) {
	a.work.state, a.work.cancel = workerIdle, nil
	a.stopElapsed()
	if result.config != nil {
		a.opts.Config = *result.config
		a.opts.Config.UI.AutoCollapseThinking = a.chat.output.AutoCollapseThinking
		a.language = result.language
		a.memory.sample(a.language)
		a.clearSelection()
		a.chat.chatProjection = chatProjection{}
		a.scrollbar = scrollbarState{}
		if result.history != nil {
			a.applyHistory(result.history)
		}
		a.stopNotice, a.status = "", ""
	}
	if result.err != nil && !errors.Is(result.err, context.Canceled) {
		a.fail(result.err)
	}
	if p := a.configPanel; p != nil && p.details != nil && p.saving {
		p.saving, p.message = false, a.status
		if result.config != nil {
			p.details.language = -1
		}
	}
}
