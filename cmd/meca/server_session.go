//go:build !tui

// Purpose: Lend read-only snapshots or exclusive session runtimes for one project.
// Pattern: Store ownership transfer at the server boundary.
// Usage: Server options use read for inspection and open for execution.
// Related: internal/runtime/workspace/workspace.go, internal/commands/server/job.go.
package main

import (
	"context"
	"errors"

	"github.com/keonho-kim/meca/internal/agent/work"
	"github.com/keonho-kim/meca/internal/commands/agentrequest"
	"github.com/keonho-kim/meca/internal/commands/conversation"
	"github.com/keonho-kim/meca/internal/commands/server"
	"github.com/keonho-kim/meca/internal/config"
	"github.com/keonho-kim/meca/internal/runtime/workspace"
	"github.com/keonho-kim/meca/internal/serverapi/detail"
	"github.com/keonho-kim/meca/internal/skills"
	"github.com/keonho-kim/meca/internal/storage/sqlite"
)

type projectSessions struct {
	workspace        *workspace.Workspace
	stores           *sqlite.Sessions
	project, display string
	pages            *detail.Cache
	skills           *skills.Reader
	current          func() config.Config
}

// Leave history readable without opening a client, claiming a writer or starting tools.
func (p *projectSessions) read(ctx context.Context, id string) (*server.Conversation, error) {
	store, err := p.stores.OpenRead(ctx, p.project, id)
	if err != nil {
		return nil, err
	}
	return p.attach(ctx, store, p.current(), false)
}

func (p *projectSessions) open(ctx context.Context, id string, create bool, cfg config.Config) (*server.Conversation, error) {
	var store *sqlite.Store
	var err error
	if create {
		store, err = p.stores.Create(ctx, p.project, p.display)
	} else {
		store, err = p.stores.Open(ctx, p.project, id)
	}
	if err != nil {
		return nil, err
	}
	if err = workspace.Claim(ctx, store, nil); err != nil {
		return nil, errors.Join(err, store.Close())
	}
	return p.attach(ctx, store, cfg, true)
}

func (p *projectSessions) attach(ctx context.Context, store *sqlite.Store, cfg config.Config, writer bool) (value *server.Conversation, err error) {
	session := store.Session()
	c := &server.Conversation{History: store, Close: store.Close}
	defer func() {
		if value == nil {
			err = errors.Join(err, c.Close())
		}
	}()
	selected, inherited, err := conversation.Selection(ctx, store, session.ID, cfg.Model)
	if err != nil {
		return nil, err
	}
	c.InheritsModel = inherited
	c.Mode, err = store.ExecutionMode(ctx)
	if err != nil {
		return nil, err
	}
	if !writer {
		c.Runtime = agentrequest.Runtime{Session: session, Selection: selected}
		return c, nil
	}
	tools, err := p.workspace.Tools(p.skills)
	if err != nil {
		return nil, err
	}
	c.Close = func() error {
		var pageErr error
		if p.pages != nil {
			pageErr = p.pages.CloseSession(session.ID)
		}
		return errors.Join(pageErr, tools.Close(), store.Close())
	}
	c.Runtime = p.workspace.Runtime(store, tools, cfg, selected)
	c.Models = store
	c.Team = p.workspace.Team(store, tools.Services())
	if c.Mode == work.Swarm {
		if err = c.Team.RestoreBoard(ctx); err != nil {
			return nil, err
		}
	}
	return c, nil
}
