// Purpose: Validate model calls against the tools exposed in this mode.
// Pattern: Single Code Mode input boundary.
// Usage: The decision loop validates the complete response before saving or running code.
// Related: internal/tools/codemode/catalog.go, internal/agent/run/codemode.go.
package run

import (
	toolapi "github.com/keonho-kim/meca/internal/agent/tool"
	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	faults "github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/tools/codemode"
)

func (s *execution) validateModelCall(calls []toolapi.Call, offered []toolapi.Definition) (validatedCall, error) {
	if len(calls) != 1 {
		return validatedCall{}, faults.New(diag.InvalidArgument, diag.CodeSingleCall)
	}
	call := calls[0]
	call.ParentExecutionID = ""
	if err := call.CheckIdentity(); err != nil {
		return validatedCall{}, err
	}
	def := toolDefinition(offered, call.Name)
	if def == nil {
		if hint := codemode.CallHint(s.context.definitions, call.Name); hint != "" {
			return validatedCall{}, faults.New(diag.InvalidArgument, diag.CodeNestedTool, hint)
		}
		return validatedCall{}, faults.New(diag.InvalidArgument, diag.CodeOnlyTool)
	}
	if len(call.Arguments) > s.limits.MaxArgumentBytes {
		return validatedCall{}, faults.Errorf(diag.RunArgumentsExceedTheConfiguredByteLimitNarrow, s.limits.MaxArgumentBytes)
	}
	_, err := toolapi.ValidateArguments(*def, call.Arguments)
	if err != nil {
		return validatedCall{}, err
	}
	return validatedCall{call: s.identifyCall(call), definition: *def}, nil
}
