// Purpose: Prepare native operations and bind execution previews to original file versions.
// Pattern: Native preparation use case.
// Usage: The task runtime calls Executor.Prepare before requesting execution.
// Related: internal/tools/local/operation.go, internal/tools/local/paths.go, internal/tools/local/diff/diff.go.
package local

import (
	"context"

	toolapi "github.com/keonho-kim/meca/internal/agent/tool"
	diagcatalog "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	faults "github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/policy"
	"github.com/keonho-kim/meca/internal/tools/local/textformat"
	"github.com/keonho-kim/meca/internal/tools/mcptool"
	"github.com/keonho-kim/meca/internal/tools/workspacegate"
)

func (executor *Executor) Prepare(ctx context.Context, scope policy.Scope, call toolapi.Call) (toolapi.Execution, error) {
	return executor.prepare(ctx, scope, call, nil)
}

// PrepareAdmitted binds command reservations before an executable candidate escapes.
func (executor *Executor) PrepareAdmitted(ctx context.Context, scope policy.Scope, call toolapi.Call, admit func(context.Context) (func(), error)) (toolapi.Execution, error) {
	if call.Name != "execute_command" || admit == nil {
		return nil, faults.Errorf(diagcatalog.LocalCommandAdmissionRequiresAnExecuteCommandCandidate)
	}
	return executor.prepare(ctx, scope, call, admit)
}

func (executor *Executor) prepare(ctx context.Context, scope policy.Scope, call toolapi.Call, admit func(context.Context) (func(), error)) (result toolapi.Execution, resultErr error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	spec, input, err := executor.parsedCall(call)
	if err != nil {
		return nil, err
	}
	if err := scope.Check(); err != nil {
		return nil, err
	}
	if executor.scoped && spec.Effect == policy.Change {
		scope = policy.Directory
	}
	var remote *mcpOperation
	if spec.Name == "mcp" {
		server, workspaceFree, err := mcptool.Bind(executor.mcp, input.Action, input.Server)
		if err != nil {
			return nil, err
		}
		remote = &mcpOperation{server: server}
		if workspaceFree {
			spec.Effect = policy.Read
		}
	}
	// Commands reserve the workspace once in the process registry. Preparing
	// a pending job must not block the dispatcher before it has a command ID.
	// MCP takes its lease at execution. A remote catalog can change between
	// two preparations and a wave must never wait on its own unsent calls.
	if spec.Effect == policy.Change && remote == nil {
		acquire := workspacegate.Acquire
		if executor.scoped && (toolapi.FileMutation(spec.Name) || spec.Name == "create_directory") {
			if executor.ActiveCommand() != "" {
				return nil, faults.Errorf(diagcatalog.LocalCommandsAreStillRunningWaitCommandOr)
			}
			acquire = workspacegate.AcquireFile
		}
		release, err := acquire(ctx)
		if err != nil {
			return nil, err
		}
		defer func() {
			if resultErr != nil {
				release()
			} else {
				result = &workspaceExecution{Execution: result, release: release}
			}
		}()
	}
	for _, text := range []string{input.Content, input.Command, input.Stdin, input.Query, input.Language, input.URL, input.Value, input.Target, input.Selector, string(input.Params)} {
		if textformat.RedactSource(text, executor.redact) != text {
			return nil, faults.Errorf(diagcatalog.LocalToolArgumentsContainAProtectedCredential)
		}
	}
	initialize := func(op *operation) {
		op.executor, op.scope, op.spec, op.input, op.callID = executor, scope, spec, input, call.ID
		op.executionID, op.batchID = call.ExecutionID, call.BatchID
		op.parentExecutionID = call.ParentExecutionID
		op.preparation = toolapi.Preparation{Name: spec.Label}
	}
	if spec.Effect == policy.Change && executor.ActiveCommand() != "" {
		return nil, faults.Errorf(diagcatalog.LocalCommandsAreStillRunningWaitCommandOr)
	}
	switch spec.Name {
	case "mcp":
		initialize(&remote.operation)
		return remote, nil
	case toolapi.WebFetch:
		op := &webFetchOperation{}
		initialize(&op.operation)
		if err := op.prepare(); err != nil {
			return nil, err
		}
		return op, nil
	case "search_skills", "load_skill", "read_skill_file":
		op := &skillOperation{}
		initialize(&op.operation)
		return op, nil
	case toolapi.Desktop:
		if executor.desktop == nil || scope != policy.System {
			return nil, faults.Errorf(diagcatalog.DesktopUnavailable)
		}
		op := &desktopOperation{}
		initialize(&op.operation)
		op.preparation.Target = input.Action
		if input.Action == "launch" {
			op.path, err = op.executable()
			if err != nil {
				return nil, err
			}
		}
		return op, nil
	case "browser_action", "browser_inspect":
		op := &browserOperation{}
		initialize(&op.operation)
		if err := op.prepareBrowser(); err != nil {
			return nil, err
		}
		return op, nil
	case "search_project":
		op := &projectSearch{}
		initialize(&op.operation)
		op.preparation.Target = input.Path
		return op, nil
	case "read_file", "list_directory":
		op := &inspection{}
		initialize(&op.operation)
		op.preparation.Target = input.Path
		return op, nil
	case "execute_command":
		op := &commandOperation{admit: admit}
		initialize(&op.operation)
		if err := op.prepareCommand(ctx, call); err != nil {
			return nil, err
		}
		return op, nil
	case "list_command_runs", "wait_command", "keep_command", "cancel_command":
		op := &commandControlOperation{}
		initialize(&op.operation)
		op.preparation.Target = input.CommandID
		return op, nil
	case "create_directory":
		op := &directoryOperation{}
		initialize(&op.operation)
		if err := op.prepareDirectories(); err != nil {
			return nil, err
		}
		return op, nil
	case "view_image", "write_file", "patch_file":
		source, err := executor.resolve(scope, input.Path)
		if err != nil {
			return nil, err
		}
		bind := func(base *operation) {
			initialize(base)
			base.preparation.Target = source.absolute
			base.preparation.Paths = []string{source.absolute}
		}
		if spec.Name == "view_image" {
			op := &imageOperation{source: source}
			bind(&op.operation)
			return op, nil
		}
		op := &fileOperation{source: source}
		bind(&op.operation)
		if err := op.prepareChange(); err != nil {
			return nil, err
		}
		return op, nil
	default:
		return nil, faults.Errorf(diagcatalog.LocalUnknownPreparedTool)
	}
}
