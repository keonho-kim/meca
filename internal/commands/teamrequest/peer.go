// Purpose: Open, configure and close exactly one private peer execution with its own bounded model scope.
// Pattern: Joined resource lifecycle at the application boundary.
// Usage: A request supplies execute to team.Run; runner callbacks keep its ordinary loop unchanged.
// Related: internal/commands/teamrequest/request.go, internal/agent/session/request.go.
package teamrequest

import (
	"context"
	"errors"

	"github.com/keonho-kim/meca/internal/agent/identity"
	"github.com/keonho-kim/meca/internal/agent/prompt"
	runrecord "github.com/keonho-kim/meca/internal/agent/record"
	"github.com/keonho-kim/meca/internal/agent/run"
	agentsession "github.com/keonho-kim/meca/internal/agent/session"
	"github.com/keonho-kim/meca/internal/agent/team"
	toolapi "github.com/keonho-kim/meca/internal/agent/tool"
	"github.com/keonho-kim/meca/internal/commands/agentrequest"
	"github.com/keonho-kim/meca/internal/diagnostics"
	"github.com/keonho-kim/meca/internal/host"
	teamtools "github.com/keonho-kim/meca/internal/tools/team"
	"github.com/keonho-kim/meca/internal/tools/team/catalog"
)

func (r *request) execute(ctx context.Context, member identity.Member, input string, peer *team.Peer) (result run.Result, resultErr error) {
	ctx = diagnostics.WithFields(ctx, "agent", member.ID)
	ctx = host.PeerScope(ctx, member.Session, member.ID)
	ctx = r.reads.WithPeer(ctx, peer.UserChanges)
	child, err := r.service.Open(ctx, member.Session)
	if err != nil {
		return result, err
	}
	defer func() { resultErr = errors.Join(resultErr, child.Close()) }()

	local, err := r.service.NewTools(LocalOptions{Directory: r.options.WorkDirectory, Host: r.options.Host, Skills: r.options.Skills, Images: r.images})
	if err != nil {
		return result, err
	}
	r.track(member.ID, local)
	defer func() { r.track(member.ID, nil); resultErr = errors.Join(resultErr, local.Close()) }()
	tools := &teamtools.Executor{Local: local, Peer: peer, Workspace: r.access, Project: r.options.Session.ProjectRoot}
	cursor, err := child.Store.ContextCursor(ctx, child.Session.ID)
	if err != nil {
		return result, err
	}
	if cursor == 0 {
		cursor = peer.InitialCursor()
	}
	peer.Cursor = cursor
	own := r.options
	own.Meter = r.options.Meter.Child()
	own.Session, own.Store, own.Tools, own.Text = child.Session, child.Store, tools, input
	own.Session.ProjectRoot = r.options.Session.ProjectRoot
	own.Images = nil // Public room owns user attachments; private journals retain its source.
	own.Skills = local.Skills()
	own.PollSteering, own.SteeringReady = nil, peer.Notifications()
	own.LoadPrompts = func() (prompt.Templates, error) { return r.templates, nil }
	if own.Board != nil {
		own.Board, err = own.Board.Join(ctx, member.Session, member.ID)
		if err != nil {
			return result, err
		}
		defer own.Board.Close()
		if own.Board.Inbox != nil {
			peer.Swarm = own.Board
		}
		if notify := own.Board.Progress; notify != nil {
			notify(own.Board.Name, "", "")
		}
	}
	action := agentrequest.New(own)
	action.Runner.SharedCatalog = &r.toolCatalog
	action.ProjectInstructions = func(ctx context.Context) (string, error) {
		r.instructions.Do(func() { r.projectInstructions, r.instructionsErr = tools.ProjectInstructions(ctx) })
		value := r.projectInstructions
		if own.Host != nil {
			value += host.Instructions(*own.Host)
		}
		return value, r.instructionsErr
	}
	action.Runner.PollContext, action.Runner.OnAnswer = peer.PollContext, peer.AfterAnswer
	action.Runner.BeforeDecision, action.Runner.ContextObservations = peer.BeginDecision, peer.ContextObservations
	action.Runner.Resume = true
	action.Runner.HideThinking = true
	emit := func(event runrecord.Event) error {
		if op := event.Operation; op != nil && op.Process != nil {
			copy := *op
			copy.AffectedPaths = tools.CommandTargets(op.Process.CommandID, !toolapi.CommandActive(op.Process.Status))
			if !op.Started {
				copy.AffectedPaths = nil
			}
			event.Operation = &copy
		}
		if event.Call != nil && catalog.IsTool(event.Call.Name) {
			event.Reference = nil
		}
		return peer.Emit(event)
	}

	return agentsession.Execute(ctx, action, emit)
}
