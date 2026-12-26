// Purpose: Route frozen external tool names while retaining real local capability ownership.
// Pattern: Explicit executor composition.
// Usage: Single and team requests bind one catalog snapshot; disconnect never falls back.
// Related: internal/tools/local/executor.go, internal/tools/external/executor.go.
package routing

import (
	"context"
	"slices"

	tool "github.com/keonho-kim/meca/internal/agent/tool"
	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	"github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/host"
	"github.com/keonho-kim/meca/internal/policy"
	"github.com/keonho-kim/meca/internal/tools/codemode"
	"github.com/keonho-kim/meca/internal/tools/external"
	"github.com/keonho-kim/meca/internal/tools/local"
	teamcatalog "github.com/keonho-kim/meca/internal/tools/team/catalog"
)

type Executor struct {
	*local.Executor
	External    *external.Executor
	definitions []tool.Definition
	Only        bool
}

func New(base *local.Executor, registry *host.Registry, context host.Context) (*Executor, error) {
	remote, err := external.New(registry, context)
	if err != nil {
		return nil, err
	}
	definitions := remote.Definitions()
	for _, d := range definitions {
		if teamcatalog.IsTool(d.Name) || d.Name == "team" || d.Name == "swarm" || d.Name == "history" || d.Name == "catalog" {
			return nil, fault.New(diag.Conflict, diag.HostInvalid, "reserved agent tool name")
		}
	}
	e := &Executor{Executor: base, External: remote, Only: context.ExternalOnly}
	for _, d := range base.Definitions() {
		include := !e.Only || codemode.Exposes(d, "skill")
		if remote.Owns(d.Name) || include && slices.ContainsFunc(definitions, func(app tool.Definition) bool { return codemode.Exposes(d, app.Name) }) {
			return nil, fault.New(diag.Conflict, diag.HostInvalid, "duplicate tool name")
		}
		if include {
			e.definitions = append(e.definitions, d)
		}
	}
	e.definitions = append(e.definitions, definitions...)
	return e, nil
}
func (e *Executor) Definitions() []tool.Definition {
	values := slices.Clone(e.definitions)
	for i := range values {
		values[i] = values[i].Clone()
	}
	return values
}
func (e *Executor) ExternalTool(name string) bool { return e.External.Owns(name) }
func (e *Executor) Prepare(ctx context.Context, scope policy.Scope, call tool.Call) (tool.Execution, error) {
	if e.External.Owns(call.Name) {
		return e.External.Prepare(ctx, scope, call)
	}
	for _, d := range e.definitions {
		if d.Name == call.Name {
			return e.Executor.Prepare(ctx, scope, call)
		}
	}
	return nil, fault.New(diag.InvalidArgument, diag.HostInvalid, "tool is not routed")
}
func (e *Executor) ValidateCallArguments(call tool.Call, definition tool.Definition) error {
	if e.External.Owns(call.Name) {
		_, err := tool.ValidateArguments(definition, call.Arguments)
		return err
	}
	return e.Executor.ValidateCallArguments(call, definition)
}
func (e *Executor) ParallelBatch(ctx context.Context, scope policy.Scope, active, calls []tool.Call, max int) (tool.BatchPlan, error) {
	for _, batch := range [][]tool.Call{active, calls} {
		for _, c := range batch {
			if e.External.Owns(c.Name) {
				count := 0
				if len(active) == 0 && len(calls) > 0 {
					count = 1
				}
				return tool.BatchPlan{Count: count, PreparationConcurrency: 1}, nil
			}
		}
	}
	return e.Executor.ParallelBatch(ctx, scope, active, calls, max)
}
