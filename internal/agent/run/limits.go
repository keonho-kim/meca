// Purpose: Define and validate model inactivity and data size limits.
// Pattern: Simple Module.
// Usage: TOML settings and Runner use Limits.
// Related: internal/agent/run/runner.go, internal/config/settings.go.
package run

import (
	toolapi "github.com/keonho-kim/meca/internal/agent/tool"
	diagcatalog "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	faults "github.com/keonho-kim/meca/internal/diagnostics/fault"
)

type Limits struct {
	MaxModelSeconds  int `toml:"max_model_seconds"`
	MaxContextBytes  int `toml:"max_context_bytes"`
	MaxArgumentBytes int `toml:"max_argument_bytes"`
}

func DefaultLimits() Limits {
	return Limits{MaxModelSeconds: 600, MaxContextBytes: 256 * 1024 * 1024, MaxArgumentBytes: toolapi.MaxArgumentsBytes}
}

func (r Runner) checkedLimits() (Limits, error) {
	limits := r.Limits
	if limits == (Limits{}) {
		limits = DefaultLimits()
	}
	return limits, limits.Check()
}

func (l Limits) Check() error {
	if l.MaxModelSeconds < 1 || l.MaxModelSeconds > 3600 || l.MaxContextBytes < 8192 || l.MaxContextBytes > 256*1024*1024 || l.MaxArgumentBytes < 1024 || l.MaxArgumentBytes > toolapi.MaxArgumentsBytes {
		return faults.Errorf(diagcatalog.RunInvalidExecutionLimits)
	}
	return nil
}
