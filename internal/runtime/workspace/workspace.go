// Purpose: Bind workspace capabilities and redaction to per-session local tools.
// Pattern: Workspace lifetime and session composition.
// Usage: Root and delegated executors share the workspace connections, never per-run state.
// Related: cmd/meca/conversation.go, cmd/meca/server_session.go, internal/runtime/workspace/team.go.
package workspace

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
	"github.com/keonho-kim/meca/internal/runtime/surface"
	"github.com/keonho-kim/meca/internal/skills"
	"github.com/keonho-kim/meca/internal/storage/sqlite"
	"github.com/keonho-kim/meca/internal/tools/browser"
	"github.com/keonho-kim/meca/internal/tools/local"
)

// Workspace owns MCP connections and borrows process services. Executable
// sessions and delegated workers each own the executor they receive.
type Workspace struct {
	Views surface.Observer
	// Only the local API and explicit headless CLI opt into native control.
	EnableDesktop bool
	Home, State   string
	Vault         *credentials.Vault
	MCP           *mcp.Runtime
	project       string
	web           *browser.Engine
	host          *host.Registry
}

func New(project, home, state string, vault *credentials.Vault, web *browser.Engine, registry *host.Registry) *Workspace {
	return &Workspace{project: project, Home: home, State: state, Vault: vault, MCP: mcp.New(state, project, vault), web: web, host: registry}
}

func (w *Workspace) Close() error { return w.MCP.Close() }

func (w *Workspace) Tools(shared *skills.Reader) (*local.Executor, error) {
	return w.executor(w.project, local.Options{Skills: shared})
}

func (w *Workspace) executor(project string, options local.Options) (*local.Executor, error) {
	options.Views, options.EnableDesktop = w.Views, w.EnableDesktop
	options.MCP, options.Browser = w.MCP, w.web
	options.RedactRange = w.Vault.RedactRange
	options.RedactionVersion = w.Vault.RedactionVersion
	options.NewChunkMask = w.Vault.NewChunkMask
	return local.NewExecutor(project, w.Home, w.State, w.Vault.Redact, options)
}

func (w *Workspace) LoadPrompts() (prompt.Templates, error) { return prompts.Load(w.State) }

func (w *Workspace) Runtime(store *sqlite.Store, executor *local.Executor, cfg config.Config, selected connection.Selection) agentrequest.Runtime {
	return agentrequest.Runtime{
		Config: cfg, Selection: selected, Session: store.Session(), Store: store, Vault: w.Vault,
		Tools: executor, Skills: executor.Skills(), LoadPrompts: w.LoadPrompts,
	}
}

// Claim serializes recovery before a requested mode change. The caller owns
// the store and must close it on failure as well as normal exit.
func Claim(ctx context.Context, store *sqlite.Store, initial *work.Mode) error {
	if err := store.ClaimSession(); err != nil {
		return err
	}
	if err := recovery.Restore(ctx, store, store.Session().ID); err != nil || initial == nil {
		return err
	}
	return store.SetExecutionMode(ctx, *initial)
}
