// Purpose: Bind peer stores, child leases and per-worker tools to the owning workspace.
// Pattern: Session-scoped capability factory.
// Usage: Interactive and restored headless requests use this service when team mode is enabled.
// Related: internal/commands/teamrequest/request.go, cmd/meca/conversation.go.
package workspace

import (
	"context"
	"errors"
	"time"

	"github.com/keonho-kim/meca/internal/agent/prompt"
	runrecord "github.com/keonho-kim/meca/internal/agent/record"
	"github.com/keonho-kim/meca/internal/agent/work"
	"github.com/keonho-kim/meca/internal/commands/teamrequest"
	"github.com/keonho-kim/meca/internal/config/prompts"
	"github.com/keonho-kim/meca/internal/storage/sqlite"
	"github.com/keonho-kim/meca/internal/tools/local"
	"github.com/keonho-kim/meca/internal/tools/local/filesystem"
	"github.com/keonho-kim/meca/internal/tools/local/process"
	"github.com/keonho-kim/meca/internal/tools/routing"
	teamtools "github.com/keonho-kim/meca/internal/tools/team"
)

func (w *Workspace) Team(root *sqlite.Store, services *process.Services) *teamrequest.Service {
	return &teamrequest.Service{
		Repository:   root,
		StreamReport: root.StreamSwarmReport,
		Workspace: func() (*filesystem.Boundary, error) {
			return filesystem.New(root.Session().ProjectRoot, w.Home, w.State)
		},
		LoadSwarm: func() (prompt.Templates, error) { return prompts.LoadProfile(w.State, prompt.Swarm) },
		Spawn: func(ctx context.Context, task work.Task) (teamrequest.Worker, error) {
			child, generation, err := root.OpenSwarmChild(ctx, task)
			if err != nil {
				return teamrequest.Worker{}, err
			}
			service := w.Team(child, services)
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
					return errors.Join(readErr, root.FinishSwarmChild(flush, child.Session().ID, generation, status, balance), child.Close())
				}}, nil
		},
		Open: func(ctx context.Context, id string) (teamrequest.Child, error) {
			store, err := root.OpenTeamAgent(ctx, id)
			if err != nil {
				return teamrequest.Child{}, err
			}
			if err := store.ClaimSession(); err != nil {
				return teamrequest.Child{}, errors.Join(err, store.Close())
			}
			return teamrequest.Child{Store: store, Session: store.Session(), Close: store.Close}, nil
		},
		NewTools: func(options teamrequest.LocalOptions) (teamtools.Local, error) {
			project := root.Session().ProjectRoot
			if options.Directory != "" {
				project = options.Directory
			}
			executor, err := w.executor(project, local.Options{
				Services: services, Scoped: options.Directory != "", Skills: options.Skills, Images: options.Images,
			})
			if err != nil {
				return nil, err
			}
			if options.Host != nil && options.Host.ToolVersion != "" {
				r, err := routing.New(executor, w.host, *options.Host)
				if err != nil {
					return nil, errors.Join(err, executor.Close())
				}
				return r, nil
			}
			return executor, nil
		},
		LoadPrompts: func() (prompt.Templates, error) { return prompts.LoadProfile(w.State, prompt.Team) },
		Record: func(ctx context.Context, event runrecord.Event) error {
			return root.RecordEvent(ctx, root.Session().ID, event)
		},
	}
}
