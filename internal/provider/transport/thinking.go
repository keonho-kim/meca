// Purpose: Recognize explicit provider rejection of automatically requested capabilities.
// Pattern: Provider capability-error interpretation.
// Usage: HTTP generation adjusts the rejected option after a rejected request.
// Related: internal/provider/transport/errors.go, internal/provider/httpclient/request.go.
package transport

import (
	"errors"
	"strings"

	"github.com/keonho-kim/meca/internal/provider/connection"
)

func ThinkingSummaryUnsupported(err error, kind connection.ProviderKind) bool {
	var response *responseError
	if !errors.As(err, &response) || response.status != 400 {
		return false
	}
	switch kind {
	case connection.OpenAI:
		return response.code == "unsupported_parameter" && (response.param == "reasoning.summary" || response.param == "reasoning")
	case connection.Gemini:
		message := strings.ToLower(response.message)
		return response.code == "INVALID_ARGUMENT" && strings.Contains(message, "thinking") && (strings.Contains(message, "not supported") || strings.Contains(message, "unsupported"))
	}
	return false
}

// CustomToolUnsupported requires rejection of the tool type before any stream.
// Authentication errors, invalid inputs and transient failures cannot change the dialect.
func CustomToolUnsupported(err error) bool {
	var r *responseError
	if !errors.As(err, &r) || r.status != 400 {
		return false
	}
	switch r.param {
	case "tools[0].type", "tools.0.type":
		return r.code == "unsupported_value" || r.code == "unsupported_parameter" || r.code == "invalid_value" && strings.Contains(strings.ToLower(r.message), "custom")
	case "tools":
		return strings.Contains(strings.ToLower(r.message), "custom") && (r.code == "unsupported_value" || r.code == "unsupported_parameter")
	}
	return false
}
