// Purpose: Wire private team stores, leases and local executors at the executable boundary.
// Pattern: Composition root.
// Usage: Interactive and restored headless requests use this service when team mode is enabled.
// Related: internal/commands/teamrequest/request.go, cmd/meca/conversation.go.
package main

import (
	"context"
	"errors"
	"github.com/keonho-kim/meca/internal/agent/work"
	"time"

	"github.com/keonho-kim/meca/internal/agent/prompt"
	runrecord "github.com/keonho-kim/meca/internal/agent/record"
	"github.com/keonho-kim/meca/internal/commands/teamrequest"
	"github.com/keonho-kim/meca/internal/config/credentials"
	"github.com/keonho-kim/meca/internal/config/prompts"
	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	"github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/host"
	"github.com/keonho-kim/meca/internal/mcp"
	"github.com/keonho-kim/meca/internal/storage/sqlite"
	"github.com/keonho-kim/meca/internal/tools/browser"
	"github.com/keonho-kim/meca/internal/tools/local"
	"github.com/keonho-kim/meca/internal/tools/local/filesystem"
	"github.com/keonho-kim/meca/internal/tools/local/process"
	"github.com/keonho-kim/meca/internal/tools/routing"
	teamtools "github.com/keonho-kim/meca/internal/tools/team"
)

func teamService(root *sqlite.Store, home, state string, vault *credentials.Vault, web *browser.Engine, executionHost *host.Registry, connections *mcp.Runtime, services *process.Services) *teamrequest.Service {
	return &teamrequest.Service{
		Repository:   root,
		StreamReport: root.StreamSwarmReport,
		Workspace:    func() (*filesystem.Boundary, error) { return filesystem.New(root.Session().ProjectRoot, home, state) },
		LoadSwarm:    func() (prompt.Templates, error) { return prompts.LoadProfile(state, prompt.Swarm) },
		Spawn: func(ctx context.Context, task work.Task) (teamrequest.Worker, error) {
			child, lease, generation, err := root.OpenSwarmChild(ctx, task)
			if err != nil {
				return teamrequest.Worker{}, err
			}
			service := teamService(child, home, state, vault, web, executionHost, connections, services)
			return teamrequest.Worker{Service: service, Store: child, Session: child.Session(),

				Finish: func(status string) error {
					// A slow ledger read must not exhaust the separate deadline for publishing the outcome.
					read, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
					usage, readErr := child.TokenUsage(read, child.Session().ID)
					cancel()
					balance := &usage
					if readErr != nil {
						balance = nil
					}
					flush, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
					defer cancel()
					return errors.Join(readErr, root.FinishSwarmChild(flush, child.Session().ID, generation, status, balance), child.Close(), lease.Close())
				}}, nil
		},
		Open: func(ctx context.Context, id string) (teamrequest.Child, error) {
			store, err := root.OpenTeamAgent(ctx, id)
			if err != nil {
				return teamrequest.Child{}, err
			}
			lease, err := store.LeaseSession()
			if err != nil {
				return teamrequest.Child{}, errors.Join(err, store.Close())
			}
			return teamrequest.Child{Store: store, Session: store.Session(), Close: func() error { return errors.Join(store.Close(), lease.Close()) }}, nil
		},
		NewTools: func(options teamrequest.LocalOptions) (teamtools.Local, error) {
			project := root.Session().ProjectRoot
			if options.Directory != "" {
				project = options.Directory
			}
			executor, err := local.NewExecutor(project, home, state, vault.Redact, local.Options{Services: services, Scoped: options.Directory != "", MCP: connections, Browser: web, Skills: options.Skills, Images: options.Images, RedactRange: vault.RedactRange, RedactionVersion: vault.RedactionVersion, NewChunkMask: vault.NewChunkMask})
			if err != nil {
				return nil, err
			}
			if options.Host != nil && options.Host.ToolVersion != "" {
				if executionHost == nil {
					_ = executor.Close()
					return nil, fault.New(diag.Unavailable, diag.HostUnavailable)
				}
				r, err := routing.New(executor, executionHost, *options.Host)
				if err != nil {
					_ = executor.Close()
				}
				return r, err
			}
			return executor, nil
		},
		LoadPrompts: func() (prompt.Templates, error) { return prompts.LoadProfile(state, prompt.Team) },
		Record: func(ctx context.Context, event runrecord.Event) error {
			return root.RecordEvent(ctx, root.Session().ID, event)
		},
	}
}
