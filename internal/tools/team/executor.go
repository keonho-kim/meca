// Purpose: Add cooperative tools while preserving ordinary local policy and owned command control.
// Pattern: Mode-scoped executor composition.
// Usage: Team request composition creates this adapter for one private participant lifetime.
// Related: internal/tools/team/coordination.go, internal/tools/team/local.go.
package team

import (
	"context"
	"sync"

	"github.com/keonho-kim/meca/internal/agent/team"
	toolapi "github.com/keonho-kim/meca/internal/agent/tool"
	"github.com/keonho-kim/meca/internal/policy"
	"github.com/keonho-kim/meca/internal/skills"
	"github.com/keonho-kim/meca/internal/tools/team/catalog"
	"github.com/keonho-kim/meca/internal/tools/team/workspace"
	"github.com/keonho-kim/meca/internal/tools/workspacegate"
)

type Local interface {
	toolapi.Executor
	PrepareAdmitted(context.Context, policy.Scope, toolapi.Call, func(context.Context) (func(), error)) (toolapi.Execution, error)
	toolapi.CommandExecutor
	ActiveCommand() string
	MissingGitMarker() bool
	ParallelBatch(context.Context, policy.Scope, []toolapi.Call, []toolapi.Call, int) (toolapi.BatchPlan, error)
	ProjectInstructions(context.Context) (string, error)
	Skills() *skills.Reader
	Close() error
}
type Executor struct {
	Local
	Peer         *team.Peer
	Workspace    *workspace.Access
	Project      string
	mu           sync.Mutex
	commandPaths map[string][]string
}

// CheckUserDecision lets the runtime reject stale waves without projecting public notes mid-call.
func (e *Executor) CheckUserDecision() error { return e.Peer.CheckUserDecision() }

func (e *Executor) ReleaseArguments() {
	if local, ok := e.Local.(interface{ ReleaseArguments() }); ok {
		local.ReleaseArguments()
	}
}
func (e *Executor) SetSkillImageInput(enabled bool) {
	if local, ok := e.Local.(interface{ SetSkillImageInput(bool) }); ok {
		local.SetSkillImageInput(enabled)
	}
}

func (e *Executor) Definitions() []toolapi.Definition {
	defs := e.Local.Definitions()
	// Only Team can convert a missing file into a pending peer handoff.
	for i := range defs {
		if defs[i].Native && defs[i].Name == "mcp" {
			defs[i].ResultAccess += ", value.reused? (Team snapshot unless fresh:true)"
		}
		if defs[i].Native && defs[i].Name == "read_file" {
			defs[i].ResultAccess += `|"pending" (value.owner, value.workRef)`
			defs[i].ResultType += ` | Page<TextValue & {path:string;owner:string;workRef:number},string,"pending">`
		}
	}
	return append(defs, catalog.Definitions()...)
}

func (e *Executor) ValidateCallArguments(call toolapi.Call, definition toolapi.Definition) error {
	if catalog.IsTool(call.Name) {
		return catalog.Validate(call)
	}
	if validator, ok := e.Local.(toolapi.CallArgumentValidator); ok {
		return validator.ValidateCallArguments(call, definition)
	}
	_, err := toolapi.ValidateArguments(definition, call.Arguments)
	return err
}

func (e *Executor) Prepare(ctx context.Context, scope policy.Scope, call toolapi.Call) (toolapi.Execution, error) {
	if catalog.IsTool(call.Name) {
		input, err := catalog.Parse(call)
		if err != nil {
			return nil, err
		}
		return &coordinationOperation{executor: e, call: call, input: input}, nil
	}
	if routed, ok := e.Local.(interface{ ExternalTool(string) bool }); ok && routed.ExternalTool(call.Name) {
		return e.prepareExternal(ctx, scope, call)
	}
	if call.Name == "search_project" || call.Name == "list_directory" {
		return e.Local.Prepare(ctx, scope, call)
	}
	if call.Name == "read_file" {
		read, err := e.Local.Prepare(ctx, scope, call)
		if err != nil {
			return nil, err
		}
		return &localOperation{executor: e, call: call, operation: read}, nil
	}
	// Match the command lock order. Scoped Team writers must not hold the
	// inner file reservation while waiting behind a broad shell lease.
	if autoFile(call.Name) || call.Name == "create_directory" {
		if pending := e.pendingCommand(); pending != nil {
			return nil, pending
		}
		release, err := workspacegate.AcquireFile(ctx)
		if err != nil {
			return nil, err
		}
		defer release()
	}
	held, paths, err := e.reserve(ctx, call)
	if err != nil {
		return nil, err
	}
	prepared := &localOperation{executor: e, call: call, held: held, paths: paths}
	var op toolapi.Execution
	if call.Name == "execute_command" {
		op, err = e.Local.PrepareAdmitted(ctx, scope, call, prepared.admitCommand)
	} else {
		op, err = e.Local.Prepare(ctx, scope, call)
	}
	if err != nil {
		prepared.Release()
		return nil, err
	}
	metadata := op.Preparation()
	targets := metadata.Paths
	if call.Name == "execute_command" {
		err = e.checkCommandOutputs(targets)
		paths = e.Peer.WorkPaths()
	} else if call.Name == "create_directory" {
		err = held.Check(targets, paths[0])
	} else {
		err = held.Check(targets, "")
	}
	if err == nil && autoFile(call.Name) {
		// The physical lease covers comparison through commit. An identical
		// write rechecks the file but cannot change it or claim peer work.
		if !metadata.Unchanged {
			err = e.Peer.BeginWrite(paths[0])
			prepared.writing = err == nil
		}
	} else if err == nil {
		err = e.checkWork(call.Name, paths)
	}
	if err != nil {
		prepared.Release()
		toolapi.Release(op)
		return nil, err
	}
	prepared.operation, prepared.paths = op, paths
	return prepared, nil
}

// EndObservations releases the participant's isolated browser and document pages.
func (e *Executor) EndObservations(ctx context.Context) error {
	if local, ok := e.Local.(interface{ EndObservations(context.Context) error }); ok {
		return local.EndObservations(ctx)
	}
	return nil
}

func (e *Executor) ObservationCursors(ctx context.Context) ([]toolapi.ObservationCursor, error) {
	if local, ok := e.Local.(toolapi.ObservationCursorSource); ok {
		return local.ObservationCursors(ctx)
	}
	return nil, nil
}
