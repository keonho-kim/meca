//go:build server

// Purpose: Compile API-only requests without browser credentials, state or routes.
// Pattern: Build-selected HTTP boundary.
// Usage: Shared transport uses bearer or first-frame authentication in server builds.
// Related: internal/serverapi/transport.go, internal/serverapi/security.go, internal/serverapi/ui_policy.go.
package serverapi

import (
	"net/http"

	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	"github.com/keonho-kim/meca/internal/diagnostics/fault"
)

type uiState struct{}

func (*uiState) cookieStream(*http.Request) bool { return false }

func (*Transport) enableUI(http.Handler) error {
	return fault.New(diag.FailedPrecondition, diag.DistributionUIFullRequired)
}
func checkUIRequest(http.ResponseWriter, *http.Request) bool { return true }
func (*uiState) staticRequest(*http.Request) bool            { return false }
func (*uiState) publicSession(*http.Request) bool            { return false }
func uiQuery(*http.Request) bool                             { return false }
func uiUpload(*http.Request) bool                            { return false }
func (*Transport) browserRequest(r *http.Request) (*http.Request, func(), bool) {
	return r, nil, false
}
