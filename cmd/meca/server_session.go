//go:build !tui

// Purpose: Acquire exclusive server conversation resources using existing recovery and request factories.
// Pattern: Composition root resource factory.
// Usage: The server service adopts the returned conversation until close or replacement.
// Related: internal/config/model.go, cmd/meca/conversation.go, cmd/meca/team.go.
package main

import (
	"context"
	"errors"

	"github.com/keonho-kim/meca/internal/agent/work"
	"github.com/keonho-kim/meca/internal/commands/server"
	"github.com/keonho-kim/meca/internal/commands/startup"
	"github.com/keonho-kim/meca/internal/config"
	"github.com/keonho-kim/meca/internal/skills"
	"github.com/keonho-kim/meca/internal/storage/sqlite"
	"github.com/keonho-kim/meca/internal/tools/local"
)

func (w workspaceTools) openServerSession(ctx context.Context, mode startup.Mode, cfg config.Config, sessions *sqlite.Sessions, skillReader *skills.Reader, id string, create bool) (value *server.Conversation, resultErr error) {
	var store *sqlite.Store
	var err error
	if create {
		store, err = sessions.Create(ctx, mode.Project, mode.Display)
	} else {
		store, err = sessions.Open(ctx, mode.Project, id)
	}
	if err != nil {
		return nil, err
	}
	defer func() {
		if value == nil {
			resultErr = errors.Join(resultErr, store.Close())
		}
	}()
	if err := store.ClaimSession(); err != nil {
		return nil, err
	}
	if err := restoreConversation(ctx, store, nil); err != nil {
		return nil, err
	}
	selected, err := store.Selection(ctx, store.Session().ID)
	if err != nil {
		return nil, err
	}
	inheritsModel := selected.InheritsDefault()
	selected, err = cfg.Model.Resolve(selected)
	if err != nil {
		return nil, err
	}
	executor, err := w.executor(mode.Project, local.Options{Skills: skillReader})
	if err != nil {
		return nil, err
	}
	defer func() {
		if value == nil {
			resultErr = errors.Join(resultErr, executor.Close())
		}
	}()
	executionMode, err := store.ExecutionMode(ctx)
	if err != nil {
		return nil, err
	}
	c := &server.Conversation{
		Runtime: w.runtime(store, executor, cfg, selected), History: store, Models: store,
		Team: w.team(store, executor.Services()), Mode: executionMode, InheritsModel: inheritsModel,
		Close: func() error { return errors.Join(executor.Close(), store.Close()) },
	}
	if c.Mode == work.Swarm {
		if err = c.Team.RestoreBoard(ctx); err != nil {
			return nil, err
		}
	}
	// Opening history does not require a reachable provider or a working
	// credential store. Start prepares the saved selection before durable admission.
	return c, nil
}
