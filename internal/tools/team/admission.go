// Purpose: Admit peer work and reserve its actual shared-workspace targets.
// Pattern: Tool-to-resource adapter.
// Usage: Executor.Prepare checks scope before constructing large local candidates.
// Related: internal/agent/team/peer.go, internal/tools/team/executor.go, internal/tools/team/workspace/workspace.go.
package team

import (
	"context"

	runrecord "github.com/keonho-kim/meca/internal/agent/record"
	toolapi "github.com/keonho-kim/meca/internal/agent/tool"
	diagcatalog "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	faults "github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/tools/team/workspace"
)

func (e *Executor) checkFileCommand() error {
	if id := e.Local.ActiveCommand(); id != "" {
		return &faults.Failure{Code: diagcatalog.TeamCommandPending, Detail: diagcatalog.Text(diagcatalog.TeamYourCommandSIsStillRunning, id), Next: diagcatalog.Text(diagcatalog.TeamUseWaitCommandOrCancelCommandWith)}
	}
	return nil
}

func autoFile(name string) bool { return toolapi.FileMutation(name) }

func (e *Executor) reserve(ctx context.Context, call toolapi.Call) (*workspace.Lease, []string, error) {
	if err := ctx.Err(); err != nil {
		return nil, nil, err
	}
	switch call.Name {
	case "read_file", "list_directory", "wait_command", "keep_command", "cancel_command", "list_command_runs", "search_skills", "load_skill", "read_skill_file":
		return nil, nil, nil
	}
	if call.Name == "view_image" || toolapi.IsBrowserTool(call.Name) {
		return nil, nil, nil
	}
	if call.Name == "mcp" {
		return nil, nil, e.Peer.CheckUserDecision()
	}
	if call.Name == "execute_command" {
		// Shell effects use the declared scope. Reserve it
		// at execution, so freezing a batch cannot wait on its own pending calls.
		return nil, nil, e.Peer.CheckUserDecision()
	}
	paths, err := e.paths(call)
	if err != nil {
		return nil, nil, err
	}
	held, err := e.reservePaths(ctx, call, paths, false)
	return held, paths, err
}

func (e *Executor) reservePaths(ctx context.Context, call toolapi.Call, paths []string, command bool) (*workspace.Lease, error) {
	obsolete, err := e.Peer.UserChanges()
	if err != nil {
		return nil, err
	}
	waiting := func() error {
		return e.Peer.Emit(runrecord.Event{Kind: "tool_waiting", CallID: call.ID, Call: &call, Text: "Waiting for shared workspace access"})
	}
	if command {
		return e.Workspace.ReserveCommand(ctx, paths, obsolete, nil)
	}
	if call.Name == "create_directory" {
		return e.Workspace.ReserveDirectory(ctx, paths[0], obsolete, waiting)
	}
	return e.Workspace.ReserveFiles(ctx, paths, obsolete, waiting)
}

func (e *Executor) paths(call toolapi.Call) ([]string, error) {
	input, err := toolapi.DisplayArgs(call.Arguments)
	if err != nil {
		return nil, err
	}
	if input.Path == "" {
		return nil, faults.Errorf(diagcatalog.TeamFileOperationHasNoTarget)
	}
	return e.canonicalPaths([]string{input.Path}, false)
}
