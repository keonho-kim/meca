//go:build !server

// Purpose: Own one terminal session's database lease, recovery and tool resources until every worker has stopped.
// Pattern: Composition Root resource lifecycle.
// Usage: start calls runConversation and creates a new store only after it returns.
// Related: cmd/meca/main.go, internal/tui/session/app.go, internal/storage/sqlite/locks_unix.go.
package main

import (
	"context"
	"errors"

	"github.com/gdamore/tcell/v3"

	"github.com/keonho-kim/meca/internal/agent/work"
	"github.com/keonho-kim/meca/internal/config"
	"github.com/keonho-kim/meca/internal/config/credentials"
	"github.com/keonho-kim/meca/internal/mcp"
	"github.com/keonho-kim/meca/internal/storage/sqlite"
	"github.com/keonho-kim/meca/internal/tools/browser"
	"github.com/keonho-kim/meca/internal/tools/local"
	tuisession "github.com/keonho-kim/meca/internal/tui/session"
)

func runConversation(ctx context.Context, screen tcell.Screen, configuration config.Config, home, state string, sessions *sqlite.Sessions, store *sqlite.Store, web *browser.Engine, initial *work.Mode) (action tuisession.Action, err error) {
	session := store.Session()
	defer func() { err = errors.Join(err, store.Close()) }()
	if err := store.ClaimSession(); err != nil {
		return tuisession.Exit, err
	}
	if err = restoreConversation(ctx, store, initial); err != nil {
		return tuisession.Exit, err
	}
	vault := &credentials.Vault{State: state}
	connections := mcp.New(state, session.ProjectRoot, vault)
	defer connections.Close()
	workspace := workspaceTools{home: home, state: state, vault: vault, connections: connections, web: web}
	executor, err := workspace.executor(session.ProjectRoot, local.Options{})
	if err != nil {
		return tuisession.Exit, err
	}
	defer func() { err = errors.Join(err, executor.Close()) }()
	return tuisession.Run(ctx, screen, tuisession.Options{
		UsageReport: sessions.UsageReport, MCP: connections, Home: home, State: state, Config: configuration,
		Store: store, Session: session, Tools: executor, Skills: executor.Skills(), Files: executor.Files, Vault: vault,
		Team: workspace.team(store, executor.Services()), LoadPrompts: workspace.loadPrompts,
		UpdateConfig: func(ctx context.Context, apply func(*config.Config)) (config.Config, error) {
			return config.Update(ctx, state, apply)
		},
	})
}
