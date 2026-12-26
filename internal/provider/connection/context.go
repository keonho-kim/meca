// Purpose: Define the configurable context budget and combine it with reported server capacity.
// Pattern: Pure limit policy.
// Usage: Config validates the global budget; generation resolves the smaller effective limit.
// Related: internal/config/settings.go, internal/provider/httpclient/request.go.
package connection

import (
	diagcatalog "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	faults "github.com/keonho-kim/meca/internal/diagnostics/fault"
)

// A positive configuration caps a reported window. Automatic mode falls
// back to this budget only when the provider supplies no capacity.
const (
	fallbackContextLength = 262144
	maxContextLength      = 1 << 30
)

func CheckContextLength(tokens int) error {
	if tokens != 0 && (tokens < 1024 || tokens > maxContextLength) {
		return faults.Errorf(diagcatalog.ConnectionContextLengthMustBeBetweenAndTokens)
	}
	return nil
}

func EffectiveContextLength(configured, reported int) int {
	if configured == 0 {
		if reported == 0 {
			return fallbackContextLength
		}
		return min(maxContextLength, reported)
	}
	if reported == 0 {
		return configured
	}
	return min(configured, reported)
}
