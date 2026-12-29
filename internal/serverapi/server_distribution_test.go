//go:build server

// Purpose: Verify the API-only transport cannot issue or accept browser credentials.
// Pattern: HTTP authentication and route contract tests.
// Usage: go test -tags=godbus_no_tcp,server ./internal/serverapi -run TestServerDistribution.
// Related: internal/serverapi/security.go, internal/serverapi/ui_disabled.go.
package serverapi

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestServerDistributionRequiresBearerAndHasNoUIRoutes(t *testing.T) {
	f := newFixture(t, nil, 1)
	transport := nativeTransport(t, f, "sse")
	for _, target := range []string{"/", "/ui/", "/v1/ui/session", "/v1/ui/login", "/v1/ui/logout", "/v1/ui/events", "/v1/ui/desktop", "/v1/ui/pick-folder", "/v1/ui/thumbnail"} {
		method := http.MethodGet
		if strings.Contains(target, "login") || strings.Contains(target, "logout") || strings.Contains(target, "pick-folder") || strings.Contains(target, "thumbnail") {
			method = http.MethodPost
		}
		r := httptest.NewRequestWithContext(t.Context(), method, "http://localhost:8787"+target, nil)
		r.Header.Set("Authorization", "Bearer "+testToken)
		w := httptest.NewRecorder()
		transport.ServeHTTP(w, r)
		if w.Code != http.StatusNotFound || len(w.Result().Cookies()) != 0 {
			t.Fatalf("UI route %s: %d", target, w.Code)
		}
	}
	r := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "http://localhost:8787/v1/command", nil)
	r.Header.Set("X-Meca-UI", "1")
	r.AddCookie(&http.Cookie{Name: "meca_ui", Value: testToken})
	w := httptest.NewRecorder()
	transport.ServeHTTP(w, r)
	if w.Code != http.StatusUnauthorized || w.Header().Get("WWW-Authenticate") != "Bearer" {
		t.Fatalf("cookie authenticated API command: %d", w.Code)
	}
	if err := transport.enableUI(http.NotFoundHandler()); err == nil {
		t.Fatal("API-only transport accepted a UI handler")
	}
}
