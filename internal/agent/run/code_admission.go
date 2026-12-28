// Purpose: Validate each new group of code-generated calls before admitting its effects.
// Pattern: Serial argument and credential boundary.
// Usage: The code dispatcher queues only validated calls and records rejected groups.
// Related: internal/agent/run/code_dispatch.go, internal/agent/run/call_validation.go.
package run

import (
	"crypto/rand"
	"errors"

	toolapi "github.com/keonho-kim/meca/internal/agent/tool"
	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	faults "github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/redaction"
	"github.com/keonho-kim/meca/internal/tools/codemode"
	"github.com/keonho-kim/meca/internal/tools/mcptool"
)

func (d *codeDispatcher) admit(inputs []codemode.Call) error {
	if len(inputs) == 0 {
		return nil
	}
	s := d.execution
	if err := d.check(); err != nil {
		return err
	}
	// Only calls emitted together can share a discovery response. A later
	// await resumes with a new group even in the same JS program.
	ctx := mcptool.DiscoveryGroup(d.ctx, inputs)
	tasks := make([]*codeTask, len(inputs))
	problems := make([]error, len(inputs))
	invalid := false
	s.checkpoint.Iteration += len(inputs)
	for i, input := range inputs {
		call := toolapi.Call{ID: "inner_" + rand.Text(), Name: input.Name, Arguments: input.Arguments, ParentExecutionID: s.code.call.ExecutionID}
		if err := redaction.CheckProtected(call.Arguments, s.runner.Redact); err != nil {
			s.code.terminal = faults.New(diag.PermissionDenied, diag.LocalToolArgumentsContainAProtectedCredential)
			call.Arguments, err = redaction.RedactJSON(call.Arguments, s.runner.Redact)
			if err != nil {
				return errors.Join(s.code.terminal, err)
			}
			call = s.identifyCall(call)
			return errors.Join(s.code.terminal, s.recordRejected(d.ctx, validatedCall{call: call}, toolapi.Result{}, s.code.terminal, s.emit))
		}
		v, err := s.validateCall(call)
		if err != nil {
			invalid = true
			problems[i] = err
			v.call = call
		}
		v.call = s.identifyCall(v.call)
		v.continuation = input.Continuation
		// Journal sequences are assigned at completion. Reserve the script's
		// position before any worker can return out of order.
		if !input.Continuation {
			v.sourceSlot = len(s.code.invocationRefs)
			s.code.invocationRefs = append(s.code.invocationRefs, 0)
		}
		tasks[i] = &codeTask{ctx: ctx, id: input.ID, call: v}
	}
	if !invalid {
		d.pending = append(d.pending, tasks...)
		return nil
	}
	// Keep earlier rejections in the same wave visible even if Promise.all
	// exposes only the first rejection and last_tool_failure holds the last.
	var previous *codeObservation
	for i, task := range tasks {
		var err error
		if problems[i] != nil {
			failure := invalidArguments(problems[i])
			err = s.recordRejected(d.ctx, task.call, toolapi.Result{Failure: failure}, problems[i], s.emit)
			if previous != nil {
				s.code.observations = append(s.code.observations, *previous)
			}
			previous = s.code.lastFailure
		} else {
			err = s.skipCalls(d.ctx, []validatedCall{task.call}, skipAfterFailure, "Another call in this wave has invalid arguments; no operation in this wave executed.")
		}
		if err != nil {
			return err
		}
	}
	d.feedback = append(d.feedback, tasks...)
	return nil
}
