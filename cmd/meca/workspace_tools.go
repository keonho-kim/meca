// Purpose: Bind workspace capabilities and redaction to per-session local tools.
// Pattern: Value factory borrowing resources from the terminal, headless or server owner.
// Usage: Root and delegated executors share the workspace connections, never per-run state.
// Related: cmd/meca/conversation.go, cmd/meca/server_session.go, cmd/meca/team.go.
package main

import (
	"context"

	"github.com/keonho-kim/meca/internal/agent/prompt"
	"github.com/keonho-kim/meca/internal/agent/session/recovery"
	"github.com/keonho-kim/meca/internal/agent/work"
	"github.com/keonho-kim/meca/internal/commands/agentrequest"
	"github.com/keonho-kim/meca/internal/config"
	"github.com/keonho-kim/meca/internal/config/credentials"
	"github.com/keonho-kim/meca/internal/config/prompts"
	"github.com/keonho-kim/meca/internal/host"
	"github.com/keonho-kim/meca/internal/mcp"
	"github.com/keonho-kim/meca/internal/provider/connection"
	"github.com/keonho-kim/meca/internal/storage/sqlite"
	"github.com/keonho-kim/meca/internal/tools/browser"
	"github.com/keonho-kim/meca/internal/tools/local"
)

type workspaceTools struct {
	home, state string
	vault       *credentials.Vault
	web         *browser.Engine
	connections *mcp.Runtime
	host        *host.Registry
}

func (w workspaceTools) executor(project string, options local.Options) (*local.Executor, error) {
	options.MCP, options.Browser = w.connections, w.web
	options.RedactRange = w.vault.RedactRange
	options.RedactionVersion = w.vault.RedactionVersion
	options.NewChunkMask = w.vault.NewChunkMask
	return local.NewExecutor(project, w.home, w.state, w.vault.Redact, options)
}

func (w workspaceTools) loadPrompts() (prompt.Templates, error) { return prompts.Load(w.state) }

func (w workspaceTools) runtime(store *sqlite.Store, executor *local.Executor, cfg config.Config, selected connection.Selection) agentrequest.Runtime {
	return agentrequest.Runtime{
		Config: cfg, Selection: selected, Session: store.Session(), Store: store, Vault: w.vault,
		Tools: executor, Skills: executor.Skills(), LoadPrompts: w.loadPrompts,
	}
}

// Apply an explicit mode only after recovery, while the caller owns the session lease.
func restoreConversation(ctx context.Context, store *sqlite.Store, initial *work.Mode) error {
	if err := recovery.Restore(ctx, store, store.Session().ID); err != nil || initial == nil {
		return err
	}
	return store.SetExecutionMode(ctx, *initial)
}
