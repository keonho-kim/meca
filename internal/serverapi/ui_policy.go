//go:build !server

// Purpose: Own full-distribution browser state and request-specific security rules.
// Pattern: Build-selected HTTP presentation adapter.
// Usage: Transport calls these before shared authentication and admission.
// Related: internal/serverapi/security.go, internal/serverapi/ui_auth.go, internal/serverapi/ui_disabled.go.
package serverapi

import (
	"net/http"
	"strings"
	"sync/atomic"

	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
)

type uiState struct {
	handler    http.Handler
	seed       string
	sessions   *browserSessions
	pickerBusy atomic.Bool
}

func checkUIRequest(w http.ResponseWriter, r *http.Request) bool {
	uiRequest := r.URL.Path == "/" || r.URL.Path == "/ui" || strings.HasPrefix(r.URL.Path, "/ui/") || strings.HasPrefix(r.URL.Path, "/v1/ui/") || r.Header.Get("X-Meca-UI") == "1" && r.Header.Get("Authorization") == ""
	if uiRequest {
		w.Header().Add("Vary", "Sec-Fetch-Site")
		w.Header().Add("Vary", "Sec-Fetch-Mode")
		w.Header().Add("Vary", "Sec-Fetch-Dest")
		w.Header().Set("Cross-Origin-Resource-Policy", "same-origin")
		if r.Header.Get("Sec-Fetch-Site") == "cross-site" && !(r.Method == "GET" && r.Header.Get("Sec-Fetch-Mode") == "navigate" && r.Header.Get("Sec-Fetch-Dest") == "document") {
			http.Error(w, diag.Text(diag.ServerapiOriginIsNotAllowed), http.StatusForbidden)
			return false
		}
	}
	return true
}

func (u *uiState) staticRequest(r *http.Request) bool {
	return u.handler != nil && (r.URL.Path == "/" || r.URL.Path == "/ui" || strings.HasPrefix(r.URL.Path, "/ui/")) && (r.Method == "GET" || r.Method == "HEAD")
}

func (u *uiState) publicSession(r *http.Request) bool {
	return u.handler != nil && (r.Method == http.MethodGet && r.URL.Path == "/v1/ui/session" ||
		r.Method == http.MethodPost && r.URL.Path == "/v1/ui/login" && strings.HasPrefix(r.Header.Get("Authorization"), "Launch "))
}

func (u *uiState) cookieStream(r *http.Request) bool {
	return u.handler != nil && r.URL.Path == "/v1/ui/events"
}

func uiQuery(r *http.Request) bool  { return strings.HasPrefix(r.URL.Path, "/ui/") }
func uiUpload(r *http.Request) bool { return r.URL.Path == "/v1/ui/thumbnail" }
