//go:build !tui

// Purpose: Compose one immutable project runtime with shared process budgets.
// Pattern: Composition root.
// Usage: The workspace registry opens and closes these resources lazily.
// Related: cmd/meca/server.go, cmd/meca/server_session.go, internal/config/model.go.
package main

import (
	"context"
	"errors"
	"path/filepath"

	"github.com/keonho-kim/meca/internal/agent/model"
	"github.com/keonho-kim/meca/internal/commands/server"
	"github.com/keonho-kim/meca/internal/commands/startup"
	"github.com/keonho-kim/meca/internal/config"
	"github.com/keonho-kim/meca/internal/config/credentials"
	"github.com/keonho-kim/meca/internal/diagnostics"
	"github.com/keonho-kim/meca/internal/host"
	"github.com/keonho-kim/meca/internal/runtime/receipt"
	"github.com/keonho-kim/meca/internal/runtime/surface"
	"github.com/keonho-kim/meca/internal/runtime/workspace"
	"github.com/keonho-kim/meca/internal/serverapi/detail"
	"github.com/keonho-kim/meca/internal/storage/filemutations"
	"github.com/keonho-kim/meca/internal/storage/serverrequests"
	"github.com/keonho-kim/meca/internal/storage/sqlite"
	"github.com/keonho-kim/meca/internal/tools/browser"
	"github.com/keonho-kim/meca/internal/tools/local"
	"github.com/keonho-kim/meca/internal/tools/workspacegate"
)

type projectDependencies struct {
	views       *surface.Registry
	onFinished  func(receipt.Task)
	host        *host.Registry
	browsers    *browser.Engine
	home, state string
	sessions    *sqlite.Sessions
	vault       *credentials.Vault
	pages       *detail.Cache
	feed        *server.Feed
	capacity    *server.Capacity
	effects     *workspacegate.Gate
	attachments *server.AttachmentPool
	current     func() config.Config
	update      func(context.Context, func(*config.Config)) (config.Config, error)
}

func (d projectDependencies) open(ctx context.Context, mode startup.Mode, workspaceID string) (runtime server.WorkspaceRuntime, err error) {
	home, state := d.home, d.state
	sessions, vault := d.sessions, d.vault
	var cleanup []func() error
	closeAll := func() error {
		var result error
		for i := len(cleanup) - 1; i >= 0; i-- {
			result = errors.Join(result, cleanup[i]())
		}
		return result
	}
	defer func() {
		if err != nil {
			err = errors.Join(err, closeAll())
		}
	}()
	owner, err := sessions.LeaseServer(mode.Project)
	if err != nil {
		return
	}
	cleanup = append(cleanup, owner.Close)
	if err = sessions.CleanupDeleted(ctx, mode.Project); err != nil {
		return
	}
	scope := receipt.ProjectScope(mode.Project)
	ledger, err := serverrequests.Open(ctx, filepath.Join(state, "server-requests"), scope)
	if err != nil {
		return
	}
	cleanup = append(cleanup, ledger.Close)
	mutationLedger, err := filemutations.Open(ctx, filepath.Join(state, "file-mutations", scope))
	if err != nil {
		return
	}
	cleanup = append(cleanup, mutationLedger.Close)

	ctx = diagnostics.WithFields(diagnostics.WithRedactor(ctx, vault.Redact), "workspace_id", workspaceID)
	files, err := local.OpenFiles(mode.Project, home, state, vault.Redact)
	if err != nil {
		return
	}
	cleanup = append(cleanup, files.Close)
	skillReader := files.SkillReader(vault.RedactRange, vault.RedactionVersion)
	project := workspace.New(mode.Project, home, state, vault, d.browsers, d.host)
	project.DisableDesktop = d.views == nil
	project.Views = surface.Observer{Registry: d.views, Workspace: workspaceID}
	project.MCP.Apps = mode.ServerOptions.UI
	cleanup = append(cleanup, project.Close)
	store := projectSessions{workspace: project, project: mode.Project, display: mode.Display, stores: sessions, pages: d.pages, skills: skillReader, current: d.current}
	models := serverModels{vault: vault, host: d.host, current: d.current}
	application, err := server.New(ctx, server.Options{
		WorkspaceID: workspaceID, Concurrency: mode.ServerOptions.Concurrency,
		Config: d.current(), CurrentConfig: d.current, UpdateConfig: d.update,
		OnFinished: d.onFinished, Attachments: d.attachments, Feed: d.feed, Capacity: d.capacity, Effects: d.effects,
		Files: files.Files, MutateEntry: files.MutateEntry, Skills: skillReader, MCP: project.MCP, BindTools: bindServerTools(d.host),
		Ledger: ledger, Mutations: mutationLedger, References: sqlite.ProjectReferences{Sessions: sessions, Project: mode.Project},
		ModelCredentials: vault, PrepareModel: models.prepare, Discover: models.discover, Diagnose: models.diagnose,
		Open: store.open, Read: store.read, List: sessions.ProjectSessionList(mode.Project),
		Delete: func(ctx context.Context, id string) error { return sessions.DeleteConversation(ctx, mode.Project, id) },
		Summaries: func(ctx context.Context, ids []string) (map[string]string, error) {
			return sessions.ConversationSummaries(ctx, mode.Project, ids)
		},
		Usage: func(ctx context.Context, id string) (model.TokenUsage, error) {
			return sessions.TokenUsage(ctx, mode.Project, id)
		},
		UsageReport: func(ctx context.Context, id string) (model.UsageReport, error) {
			return sessions.UsageReport(ctx, mode.Project, id)
		},
	})
	if err != nil {
		return
	}
	cleanup = append(cleanup, application.Close)
	if mode.Session != "" {
		if _, selectErr := application.Select(ctx, mode.Session, false); selectErr != nil {
			err = selectErr
			return
		}
	}
	runtime = server.WorkspaceRuntime{Service: application, Close: closeAll}
	return
}
