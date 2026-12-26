// Purpose: Validate native candidates without side effects before scheduling a batch.
// Pattern: Pure input boundary.
// Usage: Single and multi-call dispatch share this validation contract.
// Related: internal/agent/run/codemode.go, internal/agent/run/batch.go.
package run

import (
	"errors"

	toolapi "github.com/keonho-kim/meca/internal/agent/tool"
	diagcatalog "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	faults "github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/tools/codemode"
)

type validatedCall struct {
	continuation bool
	call         toolapi.Call
	definition   toolapi.Definition
}

func (v *validatedCall) operation() operationLabel {
	if v.definition.Name == "" {
		return operationLabel{Tool: v.call.Name}
	}
	name, action := codemode.Operation(&v.definition)
	return operationLabel{Tool: name, Action: action}
}

func toolDefinition(tools []toolapi.Definition, name string) *toolapi.Definition {
	for i := range tools {
		if tools[i].Name == name {
			return &tools[i]
		}
	}
	return nil
}

func (s *execution) codeTools() []toolapi.Definition {
	if s.runner.Delegation != nil {
		return s.parentTools
	}
	return s.context.definitions
}

func (s *execution) validateCall(original toolapi.Call) (validatedCall, error) {
	call := original
	if err := call.CheckIdentity(); err != nil {
		return validatedCall{}, err
	}
	definition := toolDefinition(s.codeTools(), call.Name)
	if definition == nil {
		return validatedCall{}, faults.Errorf(diagcatalog.RunUnknownToolSelectADeclaredNativeFunction)
	}
	v := validatedCall{call: call, definition: *definition}
	if len(call.Arguments) > s.limits.MaxArgumentBytes {
		return v, faults.Errorf(diagcatalog.RunArgumentsExceedTheConfiguredByteLimitNarrow, s.limits.MaxArgumentBytes)
	}
	var err error
	if s.runner.Delegation != nil && codemode.IsSwarmControl(call.Name) {
		err = s.runner.Delegation.ValidateCallArguments(call, *definition)
	} else if validator, ok := s.runner.Tools.(toolapi.CallArgumentValidator); ok {
		err = validator.ValidateCallArguments(call, *definition)
	} else {
		_, err = toolapi.ValidateArguments(*definition, call.Arguments)
	}
	if err != nil {
		var invalid *toolapi.ArgumentError
		if errors.As(err, &invalid) {
			codemode.DescribeArguments(definition, invalid)
		}
		return v, faults.Errorf(diagcatalog.RunArgumentValidationFailed, err)
	}

	return v, nil
}

func invalidArguments(cause error) *faults.Failure {
	return &faults.Failure{Code: diagcatalog.InvalidArgument, Detail: cause.Error(), Next: diagcatalog.Text(diagcatalog.ToolCorrectArguments), Cause: cause}
}
