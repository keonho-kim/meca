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
	"github.com/keonho-kim/meca/internal/runtime/workspace"
	"github.com/keonho-kim/meca/internal/storage/sqlite"
	tuisession "github.com/keonho-kim/meca/internal/tui/session"
)

func runConversation(ctx context.Context, screen tcell.Screen, configuration config.Config, project *workspace.Workspace, sessions *sqlite.Sessions, store *sqlite.Store, initial *work.Mode) (action tuisession.Action, err error) {
	session := store.Session()
	defer func() { err = errors.Join(err, store.Close()) }()
	if err := workspace.Claim(ctx, store, initial); err != nil {
		return tuisession.Exit, err
	}
	executor, err := project.Tools(nil)
	if err != nil {
		return tuisession.Exit, err
	}
	defer func() { err = errors.Join(err, executor.Close()) }()
	return tuisession.Run(ctx, screen, tuisession.Options{
		UsageReport: sessions.UsageReport, MCP: project.MCP, Home: project.Home, State: project.State, Config: configuration,
		Store: store, Session: session, Tools: executor, Skills: executor.Skills(), Files: executor.Files, Vault: project.Vault,
		Team: project.Team(store, executor.Services()), LoadPrompts: project.LoadPrompts,
		UpdateConfig: func(ctx context.Context, apply func(*config.Config)) (config.Config, error) {
			return config.Update(ctx, project.State, apply)
		},
	})
}
