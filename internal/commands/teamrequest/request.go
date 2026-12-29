// Purpose: Dispatch an execution mode and assemble equal peers for a team request.
// Pattern: Request-scoped application composition.
// Usage: Execute snapshots prompts and dispatches independent peer lifetimes through team.Run.
// Related: internal/commands/teamrequest/service.go, internal/commands/teamrequest/peer.go.
package teamrequest

import (
	"context"
	"sync"
	"time"

	"github.com/keonho-kim/meca/internal/agent/board"
	"github.com/keonho-kim/meca/internal/agent/channel"
	"github.com/keonho-kim/meca/internal/agent/media"
	"github.com/keonho-kim/meca/internal/agent/prompt"
	runrecord "github.com/keonho-kim/meca/internal/agent/record"
	"github.com/keonho-kim/meca/internal/agent/run"
	"github.com/keonho-kim/meca/internal/agent/session"
	"github.com/keonho-kim/meca/internal/agent/team"
	"github.com/keonho-kim/meca/internal/agent/usage"
	"github.com/keonho-kim/meca/internal/agent/work"
	"github.com/keonho-kim/meca/internal/commands/agentrequest"
	diagcatalog "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	faults "github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/mcp"
	"github.com/keonho-kim/meca/internal/processmemory"
	"github.com/keonho-kim/meca/internal/runtime/surface"
	"github.com/keonho-kim/meca/internal/skills"
	"github.com/keonho-kim/meca/internal/skills/instruction"
	"github.com/keonho-kim/meca/internal/tools/browser"
	"github.com/keonho-kim/meca/internal/tools/local"
	"github.com/keonho-kim/meca/internal/tools/local/process"
	"github.com/keonho-kim/meca/internal/tools/rtk"
	"github.com/keonho-kim/meca/internal/tools/team/workspace"
)

// Execute chooses the request once, before creating any mode-specific runner.
func Execute(ctx context.Context, s *Service, mode work.Mode, options agentrequest.Options, emit func(runrecord.Event) error) (run.Result, error) {
	ctx = surface.WithConversation(rtk.WithSummaries(ctx), options.Session.ID)
	if mode != work.Single {
		ctx = browser.WithGroup(ctx)
	}
	if store, ok := options.Store.(board.Store); ok && mode != work.Team && !options.CompactOnly {
		root := channel.Client{Store: store, Actor: channel.Actor{Space: mode.String()}}
		if mode == work.Swarm {
			root.Group = &channel.Group{}
		}
		client, err := root.Join(ctx, options.Session.ID, "")
		if err != nil {
			return run.Result{}, err
		}
		options.Board = client
		defer client.Close()
	}
	return executeMode(ctx, s, mode, options, emit, s.track)
}

// Root and delegated work share one mode dispatch. Only roots discover a
// previous interruption. Children have an explicit durable task identity.
func executeMode(ctx context.Context, s *Service, mode work.Mode, options agentrequest.Options, emit func(runrecord.Event) error, track func(string, commandSource)) (run.Result, error) {
	switch mode {
	case work.Single:
		return session.Execute(ctx, agentrequest.New(options), emit)
	case work.Team:
		if s != nil {
			var completed []string
			if options.Store != nil && (!options.Delegated || options.RestoreTeam) {
				last, err := options.Store.LatestRun(ctx, options.Session.ID)
				if err != nil {
					return run.Result{}, err
				}
				ctx = runrecord.BeginTask(ctx, mode, last)
				current := runrecord.CurrentTask(ctx)
				options.RestoreTeam = options.RestoreTeam || current.Number > 1
				if last != nil && last.Status == runrecord.Interrupted && last.Task != nil && last.Task.ID == current.ID && last.Task.Number+1 == current.Number {
					completed = last.CompletedPeers
				}
			}
			r, err := s.run(ctx, options, completed, emit, track)
			return run.Result{Status: r.Status, Text: r.Text, End: r.End, MessageRef: r.MessageRef}, err
		}
	case work.Swarm:
		if s != nil && s.Spawn != nil {
			req, err := s.Swarm(ctx, options)
			if err != nil {
				return run.Result{}, err
			}
			return session.Execute(ctx, req, emit)
		}
	}
	return run.Result{}, faults.New(diagcatalog.FailedPrecondition, diagcatalog.ServerTeamServiceIsUnavailable)
}

type request struct {
	track     func(string, commandSource)
	service   *Service
	options   agentrequest.Options
	templates prompt.Templates
	access    *workspace.Access
	images    chan struct{}

	reads               mcp.TeamReads
	toolCatalog         run.SharedCatalog
	instructions        sync.Once
	projectInstructions string
	instructionsErr     error
}

func (s *Service) run(ctx context.Context, options agentrequest.Options, completed []string, emit func(runrecord.Event) error, track func(string, commandSource)) (team.Result, error) {
	if s.Open == nil || s.NewTools == nil || s.LoadPrompts == nil || s.Repository == nil || s.Record == nil || emit == nil {
		return team.Result{}, faults.Errorf(diagcatalog.TeamrequestTeamIOFactoriesAndCallbacksAre)
	}
	if err := media.CheckInput(options.Images); err != nil {
		return team.Result{}, err
	}
	if len(options.Images) > 0 && (options.Selection.Details == nil || !options.Selection.Details.ImageInput.Supported()) {
		return team.Result{}, faults.New(diagcatalog.FailedPrecondition, diagcatalog.MediaImageInputUnavailable)
	}
	templates, err := s.LoadPrompts()
	if err != nil {
		return team.Result{}, err
	}
	if source, ok := options.Tools.(interface{ Skills() *skills.Reader }); !options.Delegated && ok && source.Skills() != nil {
		for _, name := range instruction.Mentions(options.Text) {
			doc, err := source.Skills().Load(ctx, instruction.Selector{ID: name}, true)
			if err != nil {
				return team.Result{}, err
			}
			options.SkillReads = append(options.SkillReads, doc)
		}
	}
	if options.EncodingBudget == (run.EncodingBudget{}) {
		options.EncodingBudget = run.NewEncodingBudget()
	}
	if options.Meter == nil {
		options.Meter = usage.New(time.Now())
	}
	if options.Board == nil {
		if store, ok := s.Repository.(board.Store); ok {
			options.Board = &channel.Client{Store: store, Actor: channel.Actor{Space: work.Team.String()}}
		}
	}
	current := &request{
		service: s, track: track, options: options, templates: templates, access: workspace.New(),
		images: make(chan struct{}, 1),
	}
	shareSkillPreview(ctx, &current.options)
	ctx = local.WithTeamReads(process.WithProjectionBudget(ctx))
	var task int
	if options.Board != nil {
		task = options.Board.Task
	}
	return team.Run(ctx, team.Options{InitialSize: options.TeamSize, Restore: options.RestoreTeam, CompletedPeers: completed, Task: task, Meter: options.Meter,
		Images: options.Images, Store: s.Repository, Execute: current.execute, Emit: emit, Record: s.Record,
		PollSteering: options.PollSteering, SteeringReady: options.SteeringReady, Redact: options.Vault.Redact,
		ProjectRoot: options.Session.ProjectRoot, MemoryPressure: processmemory.Pressure,
	}, options.Text)
}

// Siblings share the initial discovery hint. Explicit skill loads stay live.
// A cancelled peer must not cancel discovery for its siblings.
func shareSkillPreview(ctx context.Context, options *agentrequest.Options) {
	if options.SkillCatalog != nil {
		return
	}
	var once sync.Once
	var preview string
	discover := (*skills.Reader).ModelCatalog
	if options.Board.Shared() || options.Delegated {
		discover = (*skills.Reader).ModelSkillIDs
	}
	vault := options.Vault
	version := vault.RedactionVersion()
	options.SkillCatalog = func(reader *skills.Reader) string {
		if reader == nil || ctx.Err() != nil {
			return ""
		}
		once.Do(func() { preview = discover(reader, ctx) })
		if vault.RedactionVersion() != version {
			return ""
		}
		return preview
	}
}
