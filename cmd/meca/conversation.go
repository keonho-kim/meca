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

	"github.com/keonho-kim/meca/internal/agent/prompt"
	"github.com/keonho-kim/meca/internal/agent/session/recovery"
	"github.com/keonho-kim/meca/internal/agent/work"
	"github.com/keonho-kim/meca/internal/config"
	"github.com/keonho-kim/meca/internal/config/credentials"
	"github.com/keonho-kim/meca/internal/config/prompts"
	"github.com/keonho-kim/meca/internal/mcp"
	"github.com/keonho-kim/meca/internal/storage/sqlite"
	"github.com/keonho-kim/meca/internal/tools/browser"
	"github.com/keonho-kim/meca/internal/tools/local"
	tuisession "github.com/keonho-kim/meca/internal/tui/session"
)

func runConversation(ctx context.Context, screen tcell.Screen, configuration config.Config, home, state string, sessions *sqlite.Sessions, store *sqlite.Store, web *browser.Engine, initial *work.Mode) (action tuisession.Action, err error) {
	session := store.Session()
	defer func() { err = errors.Join(err, store.Close()) }()
	lease, leaseErr := store.LeaseSession()
	if leaseErr != nil {
		return tuisession.Exit, leaseErr
	}
	defer func() { err = errors.Join(err, lease.Close()) }()
	if err = restoreConversation(ctx, store, initial); err != nil {
		return tuisession.Exit, err
	}
	vault := &credentials.Vault{State: state}
	connections := mcp.New(state, session.ProjectRoot, vault)
	defer connections.Close()
	executor, err := local.NewExecutor(session.ProjectRoot, home, state, vault.Redact, local.Options{MCP: connections, Browser: web, RedactRange: vault.RedactRange, RedactionVersion: vault.RedactionVersion, NewChunkMask: vault.NewChunkMask})
	if err != nil {
		return tuisession.Exit, err
	}
	defer func() { err = errors.Join(err, executor.Close()) }()
	return tuisession.Run(ctx, screen, tuisession.Options{UsageReport: sessions.UsageReport, MCP: connections, Home: home, State: state, Config: configuration, Store: store, Session: session, Tools: executor, Skills: executor.Skills(), Files: executor.Files, Vault: vault, Team: teamService(store, home, state, vault, web, nil, connections, executor.Services()), LoadPrompts: func() (prompt.Templates, error) { return prompts.Load(state) }, UpdateConfig: func(ctx context.Context, apply func(*config.Config)) (config.Config, error) {
		return config.Update(ctx, state, apply)
	}})
}

// Apply an explicit mode only after recovery, while the caller owns the session lease.
func restoreConversation(ctx context.Context, store *sqlite.Store, initial *work.Mode) error {
	if err := recovery.Restore(ctx, store, store.Session().ID); err != nil || initial == nil {
		return err
	}
	return store.SetExecutionMode(ctx, *initial)
}
