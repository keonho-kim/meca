// Purpose: Define per-request file Scope and tool effect classifications.
// Pattern: Pure Function.
// Usage: File adapters and agent execution use Scope and Effect contracts.
// Related: internal/policy/path.go, internal/policy/policy_test.go, docs/development.md.

package policy

import (
	diagcatalog "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	faults "github.com/keonho-kim/meca/internal/diagnostics/fault"
)

type Scope string

const (
	Directory Scope = "directory"
	System    Scope = "system"
)

func ParseScope(value string) (Scope, error) {
	switch Scope(value) {
	case Directory, System:
		return Scope(value), nil
	default:
		return "", faults.Errorf(diagcatalog.PolicyInvalidScope, value)
	}
}

func (scope Scope) Check() error {
	_, err := ParseScope(string(scope))
	return err
}

type Effect uint8

const (
	Read Effect = iota
	Change
	Command
	ProcessControl
)
