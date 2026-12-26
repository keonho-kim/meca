// Purpose: Distinguish incomplete model output from transport failures for safe native call correction.
// Pattern: Typed model boundary error.
// Usage: Provider finish reasons and phase collectors return OutputLimitError.
// Related: internal/provider/diagnostic/check.go, internal/agent/run/generate.go.
package model

import diagcatalog "github.com/keonho-kim/meca/internal/diagnostics/catalog"

type OutputLimitError struct {
	Reason      string
	TokenLimit  bool
	PartialTool bool
	// A provider-confirmed raw script prefix is private to this decision.
	// It is never logged, persisted, or interpreted as a completed call.
	UnfinishedCode string `json:"-"`
}

func (e *OutputLimitError) Error() string {
	return diagcatalog.Text(diagcatalog.ModelOutputTruncated, e.Reason)
}
